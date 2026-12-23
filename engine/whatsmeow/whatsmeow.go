// Package whatsmeow connects the framework to WhatsApp using whatsmeow.
package whatsmeow

import (
	"context"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

// Fails to compile if Engine stops satisfying the interface.
var _ wpp.Engine = (*Engine)(nil)

// Engine receives and sends WhatsApp messages through a whatsmeow client.
type Engine struct {
	client *whatsmeow.Client
}

// New returns an Engine that uses client, which the caller must connect.
func New(client *whatsmeow.Client) *Engine {
	return &Engine{client: client}
}

// Listen calls handle for each message until ctx is canceled.
func (e *Engine) Listen(ctx context.Context, handle func(wpp.Message)) error {
	id := e.client.AddEventHandler(func(evt any) {
		if msg, ok := evt.(*events.Message); ok {
			handle(toMessage(msg))
		}
	})
	defer e.client.RemoveEventHandler(id)

	<-ctx.Done()
	return ctx.Err()
}

// Send sends a text message to a chat.
func (e *Engine) Send(ctx context.Context, chatID, text string) error {
	chat, err := types.ParseJID(chatID)
	if err != nil {
		return err
	}
	_, err = e.client.SendMessage(ctx, chat, &waE2E.Message{Conversation: &text})
	return err
}

func toMessage(evt *events.Message) wpp.Message {
	text := evt.Message.GetConversation()
	if text == "" {
		// Replies, mentions and links carry their text here.
		text = evt.Message.GetExtendedTextMessage().GetText()
	}
	return wpp.Message{
		ID:         evt.Info.ID,
		ChatID:     evt.Info.Chat.String(),
		SenderID:   evt.Info.Sender.String(),
		SenderName: evt.Info.PushName,
		Text:       text,
		IsGroup:    evt.Info.IsGroup,
		FromMe:     evt.Info.IsFromMe,
		SentAt:     evt.Info.Timestamp,
	}
}
