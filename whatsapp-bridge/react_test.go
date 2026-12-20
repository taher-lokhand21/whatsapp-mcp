package main

// Injected fake client and fixture JIDs only: nothing here reaches WhatsApp.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
)

type fakeReactClient struct {
	sentTo  []types.JID
	keys    []string
	emojis  []string
	fromMe  []bool
	sendErr error
}

func (f *fakeReactClient) BuildReaction(chat, sender types.JID, id types.MessageID, reaction string) *waProto.Message {
	f.keys = append(f.keys, id)
	f.emojis = append(f.emojis, reaction)
	f.fromMe = append(f.fromMe, sender.IsEmpty())
	return &waProto.Message{}
}

func (f *fakeReactClient) SendMessage(ctx context.Context, to types.JID, message *waProto.Message, extra ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
	f.sentTo = append(f.sentTo, to)
	return whatsmeow.SendResponse{}, f.sendErr
}

var fixtureOwn = func() []types.JID {
	return []types.JID{
		types.NewJID("10000000000", types.DefaultUserServer),
		types.NewJID("000000000000000", types.HiddenUserServer),
	}
}

func postReact(t *testing.T, h http.HandlerFunc, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/api/react", bytes.NewReader(b)))
	return rec
}

func TestReactInSelfChatByLIDAndPhone(t *testing.T) {
	f := &fakeReactClient{}
	h := reactHandler(f, fixtureOwn)
	for _, chat := range []string{"000000000000000@lid", "10000000000@s.whatsapp.net"} {
		rec := postReact(t, h, ReactRequest{ChatJID: chat, MessageID: "ABC", Emoji: "🤖"})
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d %s", chat, rec.Code, rec.Body)
		}
	}
	if len(f.sentTo) != 2 || f.sentTo[0].String() != "000000000000000@lid" || f.keys[1] != "ABC" || f.emojis[0] != "🤖" || !f.fromMe[0] {
		t.Fatalf("unexpected sends %+v", f)
	}
}

func TestReactRefusesOtherChats(t *testing.T) {
	f := &fakeReactClient{}
	h := reactHandler(f, fixtureOwn)
	for _, chat := range []string{"999999999999999@lid", "12025550123@s.whatsapp.net", "120363000000000000@g.us"} {
		rec := postReact(t, h, ReactRequest{ChatJID: chat, MessageID: "ABC", Emoji: "🤖"})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: want 403, got %d", chat, rec.Code)
		}
	}
	if len(f.sentTo) != 0 {
		t.Fatalf("sent to another chat: %v", f.sentTo)
	}
}

func TestReactRejectsBadRequests(t *testing.T) {
	f := &fakeReactClient{}
	h := reactHandler(f, fixtureOwn)
	if rec := postReact(t, h, ReactRequest{ChatJID: "000000000000000@lid", Emoji: "🤖"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing id: got %d", rec.Code)
	}
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/react", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: got %d", rec.Code)
	}
	if len(f.sentTo) != 0 {
		t.Fatal("bad request reached SendMessage")
	}
}

func TestReactReportsSendFailure(t *testing.T) {
	f := &fakeReactClient{sendErr: context.DeadlineExceeded}
	rec := postReact(t, reactHandler(f, fixtureOwn), ReactRequest{ChatJID: "000000000000000@lid", MessageID: "ABC", Emoji: "🤖"})
	var resp SendMessageResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if rec.Code != http.StatusInternalServerError || resp.Success {
		t.Fatalf("want failure, got %d %+v", rec.Code, resp)
	}
}
