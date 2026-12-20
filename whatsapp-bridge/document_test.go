package main

// Builds messages only: nothing here reaches WhatsApp.

import (
	"testing"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
)

func TestDocumentMessageCarriesFilenameAndType(t *testing.T) {
	up := whatsmeow.UploadResponse{URL: "https://example.invalid/f", DirectPath: "/f", FileLength: 42}
	cases := []struct{ path, name, mime string }{
		{"/tmp/lease/Office_Lease.pdf", "Office_Lease.pdf", "application/pdf"},
		{"/tmp/lease/Office Lease (v2).PDF", "Office Lease (v2).PDF", "application/pdf"},
		{"/tmp/a.docx", "a.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"/tmp/a.xlsx", "a.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{"/tmp/a.pptx", "a.pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
		{"/tmp/a.txt", "a.txt", "text/plain"},
		{"/tmp/a.unknownext", "a.unknownext", "application/octet-stream"},
		{"/tmp.d/README", "README", "application/octet-stream"},
	}
	for _, c := range cases {
		doc := documentMessage(c.path, "caption", up)
		if doc.GetFileName() != c.name {
			t.Errorf("%s: FileName = %q, want %q", c.path, doc.GetFileName(), c.name)
		}
		if doc.GetTitle() != c.name {
			t.Errorf("%s: Title = %q, want %q", c.path, doc.GetTitle(), c.name)
		}
		if doc.GetMimetype() != c.mime {
			t.Errorf("%s: Mimetype = %q, want %q", c.path, doc.GetMimetype(), c.mime)
		}
		if doc.GetCaption() != "caption" || doc.GetURL() != up.URL || doc.GetDirectPath() != up.DirectPath || doc.GetFileLength() != 42 {
			t.Errorf("%s: caption or upload fields lost: %v", c.path, doc)
		}
		// What a receiving client reads back.
		if _, got, _, _, _, _, _ := extractMediaInfo(&waProto.Message{DocumentMessage: doc}); got != c.name {
			t.Errorf("%s: receiver sees %q, want %q", c.path, got, c.name)
		}
	}
}
