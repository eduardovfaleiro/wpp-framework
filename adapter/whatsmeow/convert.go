package whatsmeow

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

// toMessage converte o evento e completa o que depende da conta conectada.
func (e *Engine) toMessage(ctx context.Context, evt *events.Message) wpp.Message {
	m := convert(evt)
	m.SenderID = e.phoneFor(ctx, m.SenderID)
	if m.Quote != nil {
		m.Quote.SenderID = e.phoneFor(ctx, m.Quote.SenderID)
	}
	if own := e.client.Store; own.ID != nil {
		m.MentionsMe = mentions(evt.Message, own.ID.User, own.GetLID().User)
		m.OwnChat = isOwnChat(evt.Info.Chat, *own.ID, own.GetLID())
	}
	return m
}

// isOwnChat diz se o chat é o da conta com ela mesma (pelo telefone ou pelo LID).
func isOwnChat(chat, phone, lid types.JID) bool {
	if chat.User == "" {
		return false
	}
	return chat.ToNonAD() == phone.ToNonAD() || chat.ToNonAD() == lid.ToNonAD()
}

// phoneFor troca um LID pelo telefone, quando o aparelho o conhece.
func (e *Engine) phoneFor(ctx context.Context, id string) string {
	jid, err := types.ParseJID(id)
	if err != nil || jid.Server != types.HiddenUserServer {
		return id
	}
	phone, err := e.client.Store.LIDs.GetPNForLID(ctx, jid)
	if err != nil || phone.IsEmpty() {
		return id
	}
	return phone.String()
}

// convert traduz o que o próprio evento traz.
func convert(evt *events.Message) wpp.Message {
	m := wpp.Message{
		ID:         evt.Info.ID,
		ChatID:     evt.Info.Chat.String(),
		SenderID:   senderID(evt.Info),
		SenderName: evt.Info.PushName,
		IsGroup:    evt.Info.IsGroup,
		FromMe:     evt.Info.IsFromMe,
		SentAt:     evt.Info.Timestamp,
		Quote:      quoteOf(evt.Message),
	}
	m.Text, m.Media = contentOf(evt.Message)
	return m
}

// senderID prefere o telefone ao LID quando a mensagem traz os dois.
func senderID(info types.MessageInfo) string {
	if info.Sender.Server == types.HiddenUserServer && info.SenderAlt.Server == types.DefaultUserServer {
		return info.SenderAlt.String()
	}
	return info.Sender.String()
}

// contentOf devolve o texto (ou a legenda) e o arquivo de uma mensagem.
func contentOf(msg *waE2E.Message) (string, *wpp.Media) {
	text, media := describe(msg)
	if media != nil {
		media.Payload, _ = proto.Marshal(msg)
	}
	return text, media
}

func describe(msg *waE2E.Message) (string, *wpp.Media) {
	if inner := msg.GetDocumentWithCaptionMessage().GetMessage(); inner != nil {
		msg = inner
	}
	switch {
	case msg.GetConversation() != "":
		return msg.GetConversation(), nil
	case msg.GetExtendedTextMessage() != nil: // respostas, menções e links
		return msg.GetExtendedTextMessage().GetText(), nil
	case msg.GetImageMessage() != nil:
		i := msg.GetImageMessage()
		return i.GetCaption(), &wpp.Media{Kind: wpp.MediaImage, MimeType: i.GetMimetype(), Size: i.GetFileLength()}
	case msg.GetDocumentMessage() != nil:
		d := msg.GetDocumentMessage()
		return d.GetCaption(), &wpp.Media{Kind: wpp.MediaDocument, MimeType: d.GetMimetype(), FileName: d.GetFileName(), Size: d.GetFileLength()}
	case msg.GetVideoMessage() != nil:
		v := msg.GetVideoMessage()
		return v.GetCaption(), &wpp.Media{Kind: wpp.MediaVideo, MimeType: v.GetMimetype(), Size: v.GetFileLength()}
	case msg.GetAudioMessage() != nil:
		a := msg.GetAudioMessage()
		return "", &wpp.Media{Kind: wpp.MediaAudio, MimeType: a.GetMimetype(), Size: a.GetFileLength(), Duration: time.Duration(a.GetSeconds()) * time.Second}
	}
	return "", nil
}

// contextOf devolve a parte da mensagem que guarda as menções e a mensagem marcada.
func contextOf(msg *waE2E.Message) *waE2E.ContextInfo {
	switch {
	case msg.GetExtendedTextMessage() != nil:
		return msg.GetExtendedTextMessage().GetContextInfo()
	case msg.GetImageMessage() != nil:
		return msg.GetImageMessage().GetContextInfo()
	case msg.GetDocumentMessage() != nil:
		return msg.GetDocumentMessage().GetContextInfo()
	case msg.GetVideoMessage() != nil:
		return msg.GetVideoMessage().GetContextInfo()
	case msg.GetAudioMessage() != nil:
		return msg.GetAudioMessage().GetContextInfo()
	}
	return nil
}

// quoteOf devolve a mensagem que está sendo respondida, ou nil.
func quoteOf(msg *waE2E.Message) *wpp.Quote {
	info := contextOf(msg)
	quoted := info.GetQuotedMessage()
	if quoted == nil {
		return nil
	}
	q := &wpp.Quote{ID: info.GetStanzaID(), SenderID: info.GetParticipant()}
	q.Text, q.Media = contentOf(quoted)
	return q
}

// mentions diz se a mensagem marca algum destes usuários (telefone ou LID).
func mentions(msg *waE2E.Message, users ...string) bool {
	for _, jid := range contextOf(msg).GetMentionedJID() {
		user, _, _ := strings.Cut(jid, "@")
		if user != "" && slices.Contains(users, user) {
			return true
		}
	}
	return false
}
