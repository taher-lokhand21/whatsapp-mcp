package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types"
)

// BackfillRequest asks the primary phone for messages older than the oldest
// message this bridge has stored for one chat. The phone answers with an
// ON_DEMAND HistorySync event, which handleHistorySync stores like any other.
type BackfillRequest struct {
	ChatJID string `json:"chat_jid"`
	Count   int    `json:"count"`
}

type BackfillResponse struct {
	Success  bool   `json:"success"`
	Message  string `json:"message"`
	AnchorID string `json:"anchor_id,omitempty"`
	AnchorTS string `json:"anchor_ts,omitempty"`
}

// oldestStoredMessage returns the oldest stored message in a chat, which the
// phone uses as the cursor for an on-demand history request.
func oldestStoredMessage(store *MessageStore, chatJID string) (id string, ts time.Time, fromMe bool, sender string, err error) {
	err = store.db.QueryRow(
		"SELECT id, timestamp, is_from_me, sender FROM messages WHERE chat_jid = ? ORDER BY timestamp ASC LIMIT 1",
		chatJID,
	).Scan(&id, &ts, &fromMe, &sender)
	return
}

// backfill_cursors holds, per chat, the oldest message the phone has sent in an
// on-demand sync. A batch can be made entirely of messages the bridge does not
// store (revokes, reactions, system notices); without this cursor the next
// request would anchor on the same stored message and get the same batch back.
func ensureBackfillCursorTable(store *MessageStore) {
	store.db.Exec(`CREATE TABLE IF NOT EXISTS backfill_cursors (
		chat_jid TEXT PRIMARY KEY, id TEXT, timestamp INTEGER, is_from_me BOOLEAN, participant TEXT)`)
}

func recordBackfillCursor(store *MessageStore, chatJID string, msgs []*waHistorySync.HistorySyncMsg) {
	ensureBackfillCursorTable(store)
	var oldestTS uint64
	var id, participant string
	var fromMe bool
	for _, m := range msgs {
		wm := m.GetMessage()
		ts := wm.GetMessageTimestamp()
		if ts == 0 || wm.GetKey().GetID() == "" {
			continue
		}
		if oldestTS == 0 || ts < oldestTS {
			oldestTS, id, fromMe, participant = ts, wm.GetKey().GetID(), wm.GetKey().GetFromMe(), wm.GetKey().GetParticipant()
		}
	}
	if oldestTS == 0 {
		return
	}
	store.db.Exec(`INSERT INTO backfill_cursors (chat_jid, id, timestamp, is_from_me, participant) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(chat_jid) DO UPDATE SET id=excluded.id, timestamp=excluded.timestamp,
		is_from_me=excluded.is_from_me, participant=excluded.participant
		WHERE excluded.timestamp < backfill_cursors.timestamp`,
		chatJID, id, int64(oldestTS), fromMe, participant)
}

// backfillAnchor picks the older of the cursor and the oldest stored message.
func backfillAnchor(store *MessageStore, chatJID string) (id string, ts time.Time, fromMe bool, participant string, err error) {
	ensureBackfillCursorTable(store)
	sid, sts, sFromMe, sSender, serr := oldestStoredMessage(store, chatJID)
	var cid, cPart string
	var cUnix int64
	var cFromMe bool
	cerr := store.db.QueryRow("SELECT id, timestamp, is_from_me, participant FROM backfill_cursors WHERE chat_jid = ?", chatJID).
		Scan(&cid, &cUnix, &cFromMe, &cPart)
	if cerr == nil && (serr != nil || time.Unix(cUnix, 0).Before(sts)) {
		return cid, time.Unix(cUnix, 0), cFromMe, cPart, nil
	}
	if serr != nil {
		return "", time.Time{}, false, "", serr
	}
	if sSender != "" && !strings.Contains(sSender, "@") {
		sSender += "@" + types.DefaultUserServer
	}
	return sid, sts, sFromMe, sSender, nil
}

func registerBackfillRoute(client *whatsmeow.Client, store *MessageStore) {
	http.HandleFunc("/api/backfill", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// Browsers can send "simple" cross-origin POSTs to localhost. Requiring a
		// JSON content type forces a CORS preflight (which this server never
		// approves), and any Origin header means the caller is a web page.
		if r.Header.Get("Origin") != "" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		var req BackfillRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ChatJID == "" {
			http.Error(w, "chat_jid is required", http.StatusBadRequest)
			return
		}
		if req.Count <= 0 || req.Count > 500 {
			req.Count = 200
		}
		fail := func(msg string) {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(BackfillResponse{Success: false, Message: msg})
		}
		if client == nil || !client.IsConnected() || client.Store.ID == nil {
			fail("client not connected")
			return
		}
		chat, err := types.ParseJID(req.ChatJID)
		if err != nil {
			fail(fmt.Sprintf("bad chat_jid: %v", err))
			return
		}
		id, ts, fromMe, participant, err := backfillAnchor(store, req.ChatJID)
		if err != nil {
			fail(fmt.Sprintf("no stored message to anchor on: %v", err))
			return
		}
		info := &types.MessageInfo{
			MessageSource: types.MessageSource{Chat: chat, IsFromMe: fromMe},
			ID:            id,
			Timestamp:     ts,
		}
		if participant != "" && chat.Server == types.GroupServer {
			if s, perr := types.ParseJID(participant); perr == nil {
				info.Sender = s
			}
		}
		msg := client.BuildHistorySyncRequest(info, req.Count)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := client.SendMessage(ctx, client.Store.ID.ToNonAD(), msg, whatsmeow.SendRequestExtra{Peer: true}); err != nil {
			fail(fmt.Sprintf("send history request: %v", err))
			return
		}
		json.NewEncoder(w).Encode(BackfillResponse{
			Success:  true,
			Message:  "history request sent to phone; messages arrive as an ON_DEMAND history sync",
			AnchorID: id,
			AnchorTS: ts.Format(time.RFC3339),
		})
	})
}
