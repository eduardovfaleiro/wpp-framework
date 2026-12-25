package wpp

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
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

func (e *fakeEngine) SetTyping(context.Context, string, bool) error { return nil }

func (e *fakeEngine) Download(context.Context, *Media) ([]byte, error) { return nil, nil }

func TestRunAnswersOwnerInOwnChat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{sent: make(chan string, 10), incoming: []Message{
			{ChatID: "ana", Text: "to someone else", FromMe: true},
			{ChatID: "me", Text: "to myself", FromMe: true, OwnChat: true},
		}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		New(engine, Config{}).Run(ctx, func(context.Context, []Message) (string, error) { return "ok", nil })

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

		New(engine, Config{}).Run(ctx, func(_ context.Context, messages []Message) (string, error) {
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

func TestRunNeverAnswersTheSameChatTwiceAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{sent: make(chan string, 10)}
		for i := range 20 { // uma a cada segundo, com uma pausa depois da primeira
			if i == 1 {
				engine.incoming = append(engine.incoming, make([]Message, 7)...) // só passa o tempo, em outro chat
			}
			engine.incoming = append(engine.incoming, Message{ChatID: "ana", Text: "x"})
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
		defer cancel()

		var running atomic.Int32
		New(engine, Config{}).Run(ctx, func(_ context.Context, messages []Message) (string, error) {
			if messages[0].ChatID != "ana" {
				return "", nil
			}
			if running.Add(1) > 1 {
				t.Error("two answers at once in the same chat")
			}
			defer running.Add(-1)
			time.Sleep(time.Minute) // uma IA bem lenta
			return strconv.Itoa(len(messages)), nil
		})

		if len(engine.sent) != 2 {
			t.Fatalf("sent %d messages, want 2", len(engine.sent))
		}
		if first, second := <-engine.sent, <-engine.sent; first != "ana: 1" || second != "ana: 19" {
			t.Fatalf("got %q and %q, want 1 message and then the other 19", first, second)
		}
	})
}

func TestRunAnswersChatThatNeverGoesQuiet(t *testing.T) {
	for name, test := range map[string]struct {
		cfg  Config
		want time.Duration // quando sai a primeira resposta
	}{
		"default":    {Config{}, 30 * time.Second},
		"custom":     {Config{QuietTime: 3 * time.Second, MaxWait: 10 * time.Second}, 10 * time.Second},
		"no maximum": {Config{MaxWait: time.Second}, 104 * time.Second}, // 5 s depois da última
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				engine := &fakeEngine{}
				for range 100 { // uma por segundo, sem pausa
					engine.incoming = append(engine.incoming, Message{ChatID: "ana"})
				}
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
				defer cancel()

				start := time.Now()
				answers := make(chan time.Duration, 100)
				New(engine, test.cfg).Run(ctx, func(context.Context, []Message) (string, error) {
					answers <- time.Since(start)
					return "", nil
				})

				if got := <-answers; got != test.want {
					t.Errorf("first answer after %v, want %v", got, test.want)
				}
			})
		})
	}
}

func TestRunCallsOnMessageBeforeReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{sent: make(chan string, 10), incoming: []Message{
			{ChatID: "ana", Text: "audio"},
			{ChatID: "bia", Text: "hi"},
		}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		start := time.Now()
		cfg := Config{OnMessage: func(_ context.Context, msg *Message) {
			if msg.Text == "audio" {
				time.Sleep(20 * time.Second) // uma transcrição lenta
				msg.Text = "transcribed"
			}
		}}
		New(engine, cfg).Run(ctx, func(_ context.Context, messages []Message) (string, error) {
			return messages[0].Text + " after " + time.Since(start).String(), nil
		})

		if len(engine.sent) != 2 {
			t.Fatalf("sent %d messages, want 2", len(engine.sent))
		}
		// A bia escreveu no segundo 1 e não espera a transcrição da ana.
		if got, want := <-engine.sent, "bia: hi after 6s"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		if got, want := <-engine.sent, "ana: transcribed after 20s"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestSendPausesOnlyBetweenGroups(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{sent: make(chan string, 10)}
		f := New(engine, Config{MinSendGap: 20 * time.Second, MaxSendGap: 20 * time.Second})
		start := time.Now()
		var sends sync.WaitGroup
		for _, chatID := range []string{"a@g.us", "b@g.us", "ana", "bia"} {
			sends.Go(func() {
				if err := f.SendText(t.Context(), chatID, "ok"); err != nil {
					t.Error(err)
				}
				want := time.Duration(0)
				if chatID == "b@g.us" { // só o segundo grupo espera
					want = 20 * time.Second
				}
				if at := time.Since(start); at != want {
					t.Errorf("%s: sent after %v, want %v", chatID, at, want)
				}
			})
			synctest.Wait()
		}
		sends.Wait()
	})
}
