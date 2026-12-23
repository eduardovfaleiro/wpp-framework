package wpp

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

// fakeEngine é um motor de mentira: entrega as mensagens do teste e guarda o que foi enviado.
type fakeEngine struct {
	incoming []Message
	sent     chan string
}

func (e *fakeEngine) Listen(ctx context.Context, handle func(Message)) error {
	for _, msg := range e.incoming {
		handle(msg)
		time.Sleep(time.Second)
	}
	<-ctx.Done()
	return ctx.Err()
}

func (e *fakeEngine) SendText(_ context.Context, chatID, text string) error {
	e.sent <- chatID + ": " + text
	return nil
}

func (e *fakeEngine) SendDocument(context.Context, string, string, []byte, string) error { return nil }

func (e *fakeEngine) Download(context.Context, *Media) ([]byte, error) { return nil, nil }

func TestRunAnswersOwnerInOwnChat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{sent: make(chan string, 10), incoming: []Message{
			{ChatID: "ana", Text: "to someone else", FromMe: true},
			{ChatID: "me", Text: "to myself", FromMe: true, OwnChat: true},
		}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		New(engine).Run(ctx, func(context.Context, []Message) (string, error) { return "ok", nil })

		if len(engine.sent) != 1 {
			t.Fatalf("sent %d messages, want 1", len(engine.sent))
		}
		if got := <-engine.sent; got != "me: ok" {
			t.Fatalf("got %q, want the answer in the own chat", got)
		}
	})
}

func TestRunAnswersOnceForMessagesInSequence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{sent: make(chan string, 10), incoming: []Message{
			{ChatID: "ana", Text: "hi"},
			{ChatID: "ana", Text: "my own answer", FromMe: true},
			{ChatID: "ana", Text: "how are you?"},
		}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		New(engine).Run(ctx, func(_ context.Context, messages []Message) (string, error) {
			text := ""
			for _, msg := range messages {
				text += "[" + msg.Text + "]"
			}
			return text, nil
		})

		if len(engine.sent) != 1 {
			t.Fatalf("sent %d messages, want 1", len(engine.sent))
		}
		if got, want := <-engine.sent, "ana: [hi][how are you?]"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}
