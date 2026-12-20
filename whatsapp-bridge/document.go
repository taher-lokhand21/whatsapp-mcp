package main

import (
	"mime"
	"path/filepath"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

// Listed here so the result doesn't depend on the Mac's own mime.types file.
var documentMimeTypes = map[string]string{
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".csv":  "text/csv",
	".txt":  "text/plain",
	".zip":  "application/zip",
}

func documentMimeType(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if t, ok := documentMimeTypes[ext]; ok {
		return t
	}
	if t, _, err := mime.ParseMediaType(mime.TypeByExtension(ext)); err == nil {
		return t
	}
	return "application/octet-stream"
}

// documentMessage builds an outgoing document. WhatsApp shows FileName to the
// recipient; with only Title set, phones label the file "Untitled".
func documentMessage(mediaPath, caption string, up whatsmeow.UploadResponse) *waProto.DocumentMessage {
	name := filepath.Base(mediaPath)
	return &waProto.DocumentMessage{
		FileName:      proto.String(name),
		Title:         proto.String(name),
		Caption:       proto.String(caption),
		Mimetype:      proto.String(documentMimeType(mediaPath)),
		URL:           &up.URL,
		DirectPath:    &up.DirectPath,
		MediaKey:      up.MediaKey,
		FileEncSHA256: up.FileEncSHA256,
		FileSHA256:    up.FileSHA256,
		FileLength:    &up.FileLength,
	}
}
