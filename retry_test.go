package wpp

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// flakyEngine falha nos primeiros envios.
type flakyEngine struct {
	fakeEngine
	failures int
	err      error
	attempts int
}

func (e *flakyEngine) SendText(ctx context.Context, chatID, text string) error {
	e.attempts++
	if e.attempts <= e.failures {
		return e.err
	}
	return e.fakeEngine.SendText(ctx, chatID, text)
}

func TestSendTriesAgain(t *testing.T) {
	offline := errors.New("offline")
	for name, test := range map[string]struct {
		failures int
		err      error
		attempts int
		ok       bool
	}{
		"works after two failures": {2, offline, 3, true},
		"gives up":                 {100, offline, 5, false},
		"refused by whatsapp":      {100, ErrSendRefused, 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				engine := &flakyEngine{failures: test.failures, err: test.err}
				engine.sent = make(chan string, 1)
				err := New(engine, Config{}).SendText(t.Context(), "ana", "hi")
				if (err == nil) != test.ok || engine.attempts != test.attempts {
					t.Errorf("got %v after %d attempts, want ok = %v after %d", err, engine.attempts, test.ok, test.attempts)
				}
				if err != nil && !errors.Is(err, test.err) {
					t.Errorf("the cause was lost: %v", err)
				}
			})
		})
	}
}

func TestRunAsksTheAgentAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{sent: make(chan string, 10), incoming: []Message{{ChatID: "ana", Text: "a"}}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		calls := 0
		New(engine, Config{}).Run(ctx, func(ctx context.Context, messages []Message) (string, error) {
			calls++
			switch calls {
			case 1:
				return "", errors.New("the AI is down")
			case 2:
				panic("boom")
			}
			return echo(ctx, messages)
		})
		if calls != 3 || len(engine.sent) != 1 {
			t.Errorf("asked %d times and sent %d, want 3 and 1", calls, len(engine.sent))
		}
	})
}

// Um envio que já esgotou as tentativas dentro da reply não pode recomeçar tudo.
func TestRunDoesNotRepeatReplyAfterSendGaveUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &flakyEngine{failures: 100, err: errors.New("offline")}
		engine.incoming = []Message{{ChatID: "ana"}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()

		f, calls := New(engine, Config{}), 0
		f.Run(ctx, func(ctx context.Context, messages []Message) (string, error) {
			calls++
			return "", f.SendText(ctx, "ana", "hi")
		})
		if calls != 1 || engine.attempts != 5 {
			t.Errorf("asked %d times and tried to send %d, want 1 and 5", calls, engine.attempts)
		}
	})
}
