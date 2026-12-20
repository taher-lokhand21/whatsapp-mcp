package main

// POST /api/react: lets an agent built on this bridge ack each command the
// account owner sends (for example with a 🤖 reaction). Reactions are only allowed in the account's own chat (by phone JID or
// LID) and only on our own messages, so the endpoint can't touch anyone else.

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
)

type ReactRequest struct {
	ChatJID   string `json:"chat_jid"`
	MessageID string `json:"message_id"`
	Emoji     string `json:"emoji"`
}

// reactClient is the part of *whatsmeow.Client the handler uses; tests pass a fake.
type reactClient interface {
	BuildReaction(chat, sender types.JID, id types.MessageID, reaction string) *waProto.Message
	SendMessage(ctx context.Context, to types.JID, message *waProto.Message, extra ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error)
}

func reactHandler(client reactClient, ownJIDs func() []types.JID) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		reply := func(status int, ok bool, message string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(SendMessageResponse{Success: ok, Message: message})
		}
		if r.Method != http.MethodPost {
			reply(http.StatusMethodNotAllowed, false, "POST only")
			return
		}
		var req ReactRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			reply(http.StatusBadRequest, false, "invalid request")
			return
		}
		if req.ChatJID == "" || req.MessageID == "" || req.Emoji == "" || len(req.Emoji) > 32 {
			reply(http.StatusBadRequest, false, "chat_jid, message_id and a short emoji are required")
			return
		}
		chat, err := types.ParseJID(req.ChatJID)
		if err != nil {
			reply(http.StatusBadRequest, false, "invalid chat_jid")
			return
		}
		self := false
		for _, own := range ownJIDs() {
			if !own.IsEmpty() && own.User == chat.User && own.Server == chat.Server {
				self = true
			}
		}
		if !self {
			reply(http.StatusForbidden, false, "reactions are only allowed in the self chat")
			return
		}
		chat = chat.ToNonAD()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		// Empty sender: the key is FromMe, which every message in the self chat is.
		msg := client.BuildReaction(chat, types.EmptyJID, types.MessageID(req.MessageID), req.Emoji)
		if _, err := client.SendMessage(ctx, chat, msg); err != nil {
			reply(http.StatusInternalServerError, false, "send failed: "+err.Error())
			return
		}
		reply(http.StatusOK, true, "reacted")
	}
}

// ownJIDsOf returns the linked account's phone JID and LID.
func ownJIDsOf(client *whatsmeow.Client) func() []types.JID {
	return func() []types.JID {
		return []types.JID{client.Store.GetJID().ToNonAD(), client.Store.GetLID().ToNonAD()}
	}
}
