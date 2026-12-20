package main

import (
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waCommon"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestExtractTextKeepsPlainAndExtendedText(t *testing.T) {
	if got := extractTextContent(&waProto.Message{Conversation: proto.String("plain")}); got != "plain" {
		t.Fatalf("conversation: got %q", got)
	}
	ext := &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String("with link")}}
	if got := extractTextContent(ext); got != "with link" {
		t.Fatalf("extended text: got %q", got)
	}
}

func TestExtractTextReadsWhatsAppEventCards(t *testing.T) {
	start := time.Date(2026, 11, 15, 3, 0, 0, 0, time.UTC).Unix()
	msg := &waProto.Message{EventMessage: &waProto.EventMessage{
		Name:        proto.String("Waras Darees Izzan at Masjid-e-Mohammedi"),
		Description: proto.String("Darees ane Jaman nu izzan"),
		StartTime:   proto.Int64(start),
		Location: &waProto.LocationMessage{
			Name:    proto.String("Masjid-e-Mohammedi"),
			Address: proto.String("1121 Old Canyon Road, Fremont"),
		},
	}}
	got := extractTextContent(msg)
	for _, want := range []string{
		"[WhatsApp Event] Waras Darees Izzan at Masjid-e-Mohammedi",
		"Starts: 2026-11-15T03:00:00Z",
		"Location: Masjid-e-Mohammedi, 1121 Old Canyon Road, Fremont",
		"Darees ane Jaman nu izzan",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("event text missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "Cancelled") {
		t.Fatalf("live event marked cancelled: %q", got)
	}
}

func TestExtractTextMarksCancelledEvents(t *testing.T) {
	msg := &waProto.Message{EventMessage: &waProto.EventMessage{
		Name:       proto.String("Majlis"),
		IsCanceled: proto.Bool(true),
	}}
	if got := extractTextContent(msg); !strings.Contains(got, "Cancelled: yes") {
		t.Fatalf("cancelled event not marked: %q", got)
	}
}

func TestExtractTextReadsMediaCaptions(t *testing.T) {
	cases := map[string]*waProto.Message{
		"image":    {ImageMessage: &waProto.ImageMessage{Caption: proto.String("image caption")}},
		"video":    {VideoMessage: &waProto.VideoMessage{Caption: proto.String("video caption")}},
		"document": {DocumentMessage: &waProto.DocumentMessage{Caption: proto.String("document caption")}},
	}
	for kind, msg := range cases {
		if got := extractTextContent(msg); got != kind+" caption" {
			t.Fatalf("%s caption: got %q", kind, got)
		}
	}
}

func TestExtractTextReadsPolls(t *testing.T) {
	msg := &waProto.Message{PollCreationMessageV3: &waProto.PollCreationMessage{
		Name: proto.String("Who is coming Saturday?"),
		Options: []*waProto.PollCreationMessage_Option{
			{OptionName: proto.String("Yes")},
			{OptionName: proto.String("No")},
		},
	}}
	got := extractTextContent(msg)
	if !strings.Contains(got, "[Poll] Who is coming Saturday?") || !strings.Contains(got, "- Yes") {
		t.Fatalf("poll text: got %q", got)
	}
}

func TestExtractTextReadsEditsWithOriginalID(t *testing.T) {
	msg := &waProto.Message{ProtocolMessage: &waProto.ProtocolMessage{
		Type:          waProto.ProtocolMessage_MESSAGE_EDIT.Enum(),
		Key:           &waCommon.MessageKey{ID: proto.String("ORIGINAL123")},
		EditedMessage: &waProto.Message{Conversation: proto.String("Time changed to 8 pm")},
	}}
	got := extractTextContent(msg)
	if got != "[Edit of message ORIGINAL123] Time changed to 8 pm" {
		t.Fatalf("edit text: got %q", got)
	}
}

func TestExtractTextIgnoresRevokesAndReactions(t *testing.T) {
	revoke := &waProto.Message{ProtocolMessage: &waProto.ProtocolMessage{
		Type: waProto.ProtocolMessage_REVOKE.Enum(),
		Key:  &waCommon.MessageKey{ID: proto.String("X")},
	}}
	reaction := &waProto.Message{ReactionMessage: &waProto.ReactionMessage{Text: proto.String("👍")}}
	if got := extractTextContent(revoke); got != "" {
		t.Fatalf("revoke stored as text: %q", got)
	}
	if got := extractTextContent(reaction); got != "" {
		t.Fatalf("reaction stored as text: %q", got)
	}
}

func TestSkippedMessageKindsNamesTheSetFields(t *testing.T) {
	msg := &waProto.Message{ReactionMessage: &waProto.ReactionMessage{Text: proto.String("👍")}}
	if got := messageKinds(msg); got != "reactionMessage" {
		t.Fatalf("kinds: got %q", got)
	}
}
