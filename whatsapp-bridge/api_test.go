package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

func freePort(t *testing.T) (int, net.Listener) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return l.Addr().(*net.TCPAddr).Port, l
}

func savedToken(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("store/api-token")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func TestAPIStopsWhenAnotherProgramHasThePort(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("store", 0700); err != nil {
		t.Fatal(err)
	}
	port, squatter := freePort(t)
	defer squatter.Close()
	if _, err := openAPI(port); err == nil {
		t.Fatal("started on a port that was taken")
	}
	if _, err := os.Stat("store/api-token"); err == nil {
		t.Fatal("wrote a token with nothing of ours listening")
	}
}

func TestAPITokenIsNewEachStart(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("store", 0700); err != nil {
		t.Fatal(err)
	}
	old := strings.Repeat("a", 64)
	if err := os.WriteFile("store/api-token", []byte(old), 0644); err != nil {
		t.Fatal(err)
	}
	port, l := freePort(t)
	l.Close()
	api, err := openAPI(port)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat("store/api-token"); err != nil || (os.PathSeparator == '/' && info.Mode().Perm() != 0600) {
		t.Fatalf("token file: %v %v", info, err)
	}
	ask := func(token string) int {
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/nothing-here", port), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if got := ask(old); got != 401 {
		t.Errorf("last start's token got %d", got)
	}
	if got := ask(savedToken(t)); got != 503 {
		t.Errorf("before WhatsApp is connected: got %d", got)
	}
	api.ready.Store(true)
	if got := ask(savedToken(t)); got != 404 {
		t.Errorf("once connected: got %d", got)
	}
}

func TestForwarded(t *testing.T) {
	fwd := &waProto.ContextInfo{IsForwarded: proto.Bool(true), ForwardingScore: proto.Uint32(1)}
	forwarded := map[string]*waProto.Message{
		"text":       {ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String("hi"), ContextInfo: fwd}},
		"voice note": {AudioMessage: &waProto.AudioMessage{ContextInfo: fwd}},
		"location":   {LocationMessage: &waProto.LocationMessage{ContextInfo: fwd}},
		"document with a caption": {DocumentWithCaptionMessage: &waProto.FutureProofMessage{
			Message: &waProto.Message{DocumentMessage: &waProto.DocumentMessage{ContextInfo: fwd}}}},
	}
	for name, m := range forwarded {
		if !isForwarded(m) {
			t.Errorf("%s: missed", name)
		}
	}
	quoting := &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String("yes"), ContextInfo: &waProto.ContextInfo{
		StanzaID: proto.String("Q1"), QuotedMessage: &waProto.Message{Conversation: proto.String("lunch?")}}}}
	for name, m := range map[string]*waProto.Message{"nothing": nil, "typed": {Conversation: proto.String("hi")}, "a reply": quoting} {
		if isForwarded(m) {
			t.Errorf("%s: called forwarded", name)
		}
	}
	if id, text := replyContext(quoting); id != "Q1" || text != "lunch?" {
		t.Errorf("reply context: %q %q", id, text)
	}
}

func TestHistoryDoesNotForgetWhatWasKnown(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("store", 0700); err != nil {
		t.Fatal(err)
	}
	store, err := NewMessageStore()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now()
	if err := store.StoreChat("me@lid", "Me", now); err != nil {
		t.Fatal(err)
	}
	save := func(id, text string, about MessageContext) {
		if err := store.StoreMessage(id, "me@lid", "me", text, now, true, "", "", "", nil, nil, nil, 0, about); err != nil {
			t.Fatal(err)
		}
	}
	phone := uint16(0)
	save("A", "pay this", MessageContext{QuotedID: "Q1", QuotedText: "lunch?", SenderDevice: &phone, Forwarded: true})
	save("B", "typed", MessageContext{SenderDevice: &phone})
	save("A", "pay this", MessageContext{}) // the same message again, from history
	save("C", "passed on, from history", MessageContext{Forwarded: true})
	for id, want := range map[string]string{"A": "1|1|Q1|0", "B": "2|0||0", "C": "3|1||-1"} {
		var got string
		row := store.db.QueryRow("SELECT rowid || '|' || forwarded || '|' || quoted_id || '|' || COALESCE(sender_device, -1) FROM messages WHERE id = ?", id)
		if err := row.Scan(&got); err != nil || got != want {
			t.Errorf("%s: got %q (%v), want %q", id, got, err, want)
		}
	}
}
