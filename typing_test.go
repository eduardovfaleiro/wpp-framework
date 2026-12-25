package wpp

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// typingEngine anota cada aviso de "digitando...".
type typingEngine struct {
	fakeEngine
	mu    sync.Mutex
	calls []bool
	err   error
}

func (e *typingEngine) SetTyping(_ context.Context, _ string, typing bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, typing)
	return e.err
}

func TestTypingRenewsUntilStopped(t *testing.T) {
	for name, err := range map[string]error{"works": nil, "whatsapp is down": errors.New("down")} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				engine := &typingEngine{err: err}
				stop := New(engine, Config{}).Typing(t.Context(), "ana")
				time.Sleep(20 * time.Second) // avisa aos 0, 8 e 16 s
				stop()
				stop() // chamar de novo não faz nada
				time.Sleep(time.Minute)
				if want := []bool{true, true, true, false}; !slices.Equal(engine.calls, want) {
					t.Errorf("got %v, want %v", engine.calls, want)
				}
			})
		})
	}
}

func TestTypingStopsWhenCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &typingEngine{}
		ctx, cancel := context.WithCancel(t.Context())
		New(engine, Config{}).Typing(ctx, "ana")
		synctest.Wait()
		cancel()
		synctest.Wait()
		if want := []bool{true, false}; !slices.Equal(engine.calls, want) {
			t.Errorf("got %v, want %v", engine.calls, want)
		}
	})
}
