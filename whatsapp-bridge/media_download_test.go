package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadPathRetainsSignedQuery(t *testing.T) {
	input := "https://mmg.whatsapp.net/v/t62/test.enc?ccb=11-4&oh=fixture%2Fsignature&oe=fixture#m"
	want := "/v/t62/test.enc?ccb=11-4&oh=fixture%2Fsignature&oe=fixture"
	if got := extractDirectPathFromURL(input); got != want {
		t.Fatalf("signed download path changed: got %q, want %q", got, want)
	}
}

func TestDownloadDoesNotReuseAnotherMessagesFilename(t *testing.T) {
	// A non-routable fixture and nil client make this entirely local.
	t.Chdir(t.TempDir())
	store, err := NewMessageStore()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	chat := "fixture@invalid"
	if _, err = store.db.Exec("INSERT INTO chats (jid,name) VALUES (?,?)", chat, "fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err = store.db.Exec("INSERT INTO messages (id,chat_jid,media_type,filename,url,media_key,file_sha256,file_enc_sha256,file_length) VALUES (?,?,?,?,?,?,?,?,?)",
		"fixture-second", chat, "video", "same-time.mp4", "", []byte{}, []byte{}, []byte{}, 0); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join("store", chat), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join("store", chat, "same-time.mp4"), []byte("a different video"), 0600); err != nil {
		t.Fatal(err)
	}
	success, _, _, _, err := downloadMedia(nil, store, "fixture-second", chat)
	if success || err == nil {
		t.Fatal("returned a different message's cached video")
	}
}
