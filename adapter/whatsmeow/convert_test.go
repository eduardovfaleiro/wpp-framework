package whatsmeow

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

func event(msg *waE2E.Message) *events.Message { return &events.Message{Message: msg} }

func TestConvertText(t *testing.T) {
	for name, msg := range map[string]*waE2E.Message{
		"plain":    {Conversation: proto.String("hi")},
		"extended": {ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("hi")}},
	} {
		m := convert(event(msg))
		if m.Text != "hi" || m.Media != nil || m.Quote != nil {
			t.Errorf("%s: %+v", name, m)
		}
	}
}

func TestConvertMediaKeepsPayload(t *testing.T) {
	image := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Caption: proto.String("the bill"), Mimetype: proto.String("image/jpeg"), FileLength: proto.Uint64(42),
	}}
	m := convert(event(image))
	if m.Text != "the bill" || m.Media == nil || m.Media.Kind != wpp.MediaImage || m.Media.MimeType != "image/jpeg" || m.Media.Size != 42 {
		t.Fatalf("message: %+v media: %+v", m, m.Media)
	}
	raw := &waE2E.Message{}
	if err := proto.Unmarshal(m.Media.Payload, raw); err != nil || raw.GetImageMessage() == nil {
		t.Fatalf("payload cannot be used to download: %v %+v", err, raw)
	}
}

func TestConvertDocumentWithCaption(t *testing.T) {
	doc := &waE2E.Message{DocumentWithCaptionMessage: &waE2E.FutureProofMessage{Message: &waE2E.Message{
		DocumentMessage: &waE2E.DocumentMessage{Caption: proto.String("here"), FileName: proto.String("menu.pdf")},
	}}}
	m := convert(event(doc))
	if m.Text != "here" || m.Media == nil || m.Media.Kind != wpp.MediaDocument || m.Media.FileName != "menu.pdf" {
		t.Fatalf("message: %+v media: %+v", m, m.Media)
	}
}

func TestConvertAudio(t *testing.T) {
	audio := &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
		Mimetype: proto.String("audio/ogg; codecs=opus"), Seconds: proto.Uint32(7),
	}}
	m := convert(event(audio))
	if m.Media == nil || m.Media.Kind != wpp.MediaAudio || m.Media.Duration != 7*time.Second || len(m.Media.Payload) == 0 {
		t.Fatalf("message: %+v media: %+v", m, m.Media)
	}
}

func TestConvertReplyKeepsQuote(t *testing.T) {
	reply := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String("look at this one"),
		ContextInfo: &waE2E.ContextInfo{
			StanzaID:      proto.String("q1"),
			Participant:   proto.String("5500000000001@s.whatsapp.net"),
			QuotedMessage: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("photo")}},
		},
	}}
	q := convert(event(reply)).Quote
	if q == nil || q.ID != "q1" || q.SenderID != "5500000000001@s.whatsapp.net" || q.Text != "photo" {
		t.Fatalf("quote: %+v", q)
	}
	if q.Media == nil || q.Media.Kind != wpp.MediaImage || len(q.Media.Payload) == 0 {
		t.Fatalf("quoted photo cannot be downloaded: %+v", q)
	}
}

func TestSenderIDPrefersPhone(t *testing.T) {
	lid := types.NewJID("123", types.HiddenUserServer)
	phone := types.NewJID("5500000000001", types.DefaultUserServer)

	both := types.MessageInfo{MessageSource: types.MessageSource{Sender: lid, SenderAlt: phone}}
	if got := senderID(both); got != phone.String() {
		t.Errorf("got %s, want the phone", got)
	}
	onlyLID := types.MessageInfo{MessageSource: types.MessageSource{Sender: lid}}
	if got := senderID(onlyLID); got != lid.String() {
		t.Errorf("got %s, want the LID", got)
	}
}

func TestMentions(t *testing.T) {
	msg := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		ContextInfo: &waE2E.ContextInfo{MentionedJID: []string{"123@lid"}},
	}}
	if !mentions(msg, "5500000000001", "123") {
		t.Error("mention by LID not found")
	}
	if mentions(msg, "5500000000001") || mentions(&waE2E.Message{Conversation: proto.String("hi")}, "123", "") {
		t.Error("found a mention of someone else")
	}
}

func TestIsOwnChat(t *testing.T) {
	phone := types.JID{User: "5500000000001", Device: 12, Server: types.DefaultUserServer}
	lid := types.JID{User: "123", Device: 12, Server: types.HiddenUserServer}
	for chat, want := range map[types.JID]bool{
		types.NewJID("5500000000001", types.DefaultUserServer): true,
		types.NewJID("123", types.HiddenUserServer):            true,
		types.NewJID("5500000000002", types.DefaultUserServer): false,
		types.NewJID("123", types.DefaultUserServer):           false, // mesmo número, mas não é o LID
		types.NewJID("5500000000001", types.GroupServer):       false,
		{}: false,
	} {
		if got := isOwnChat(chat, phone, lid); got != want {
			t.Errorf("%q: got %v, want %v", chat, got, want)
		}
	}
}
