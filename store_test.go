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

// fakeStore é um Store na memória, que sobrevive de um Framework para o outro.
type fakeStore struct {
	mu       sync.Mutex
	messages []Message
	err      error // devolvido por Save e Delete
}

func (s *fakeStore) Save(_ context.Context, msg Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		s.messages = append(s.messages, msg)
	}
	return s.err
}

func (s *fakeStore) Delete(_ context.Context, messages []Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = slices.DeleteFunc(s.messages, func(saved Message) bool {
		return slices.ContainsFunc(messages, func(m Message) bool { return m.ID == saved.ID })
	})
	return s.err
}

func (s *fakeStore) Load(context.Context) ([]Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.messages), nil
}

func (s *fakeStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.messages)
}

// echo responde com o texto de todas as mensagens.
func echo(_ context.Context, messages []Message) (string, error) {
	text := ""
	for _, msg := range messages {
		text += msg.Text
	}
	return text, nil
}

func TestRunAnswersOnTheNextStartWhatWasLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &fakeStore{}
		incoming := []Message{{ID: "1", ChatID: "ana", Text: "a"}, {ID: "2", ChatID: "ana", Text: "b"}}

		// Encerra antes dos 5 s de silêncio.
		first := &fakeEngine{sent: make(chan string, 10), incoming: incoming}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		New(first, Config{Store: store}).Run(ctx, echo)
		if len(first.sent) != 0 || store.count() != 2 {
			t.Fatalf("sent %d and stored %d, want 0 and 2", len(first.sent), store.count())
		}

		second := &fakeEngine{sent: make(chan string, 10)}
		ctx, cancel = context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		New(second, Config{Store: store}).Run(ctx, echo)
		if len(second.sent) != 1 {
			t.Fatalf("sent %d messages, want 1", len(second.sent))
		}
		if got := <-second.sent; got != "ana: ab" {
			t.Errorf("got %q, want the two messages in order", got)
		}
		if store.count() != 0 {
			t.Errorf("%d answered messages still stored", store.count())
		}
	})
}

func TestRunForgetsMessagesTheAgentIgnored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &fakeStore{}
		engine := &fakeEngine{incoming: []Message{{ID: "1", ChatID: "ana"}}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		New(engine, Config{Store: store}).Run(ctx, func(context.Context, []Message) (string, error) { return "", nil })
		if store.count() != 0 {
			t.Errorf("%d messages still stored", store.count())
		}
	})
}

func TestRunAnswersEvenWithTheStoreDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{sent: make(chan string, 10), incoming: []Message{{ID: "1", ChatID: "ana", Text: "a"}}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		New(engine, Config{Store: &fakeStore{err: errors.New("down")}}).Run(ctx, echo)
		if len(engine.sent) != 1 {
			t.Fatalf("sent %d messages, want 1", len(engine.sent))
		}
	})
}

func TestRunFinishesTheSendInProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &fakeStore{}
		engine := &slowEngine{fakeEngine{sent: make(chan string, 10), incoming: []Message{{ID: "1", ChatID: "ana", Text: "a"}}}}
		// A resposta começa a sair aos 5 s e leva 10; o programa é encerrado aos 7.
		ctx, cancel := context.WithTimeout(t.Context(), 7*time.Second)
		defer cancel()
		New(engine, Config{Store: store}).Run(ctx, echo)
		if len(engine.sent) != 1 || store.count() != 0 {
			t.Errorf("sent %d and stored %d, want 1 and 0", len(engine.sent), store.count())
		}
	})
}

// slowEngine demora para enviar e desiste se for desconectado no meio.
type slowEngine struct{ fakeEngine }

func (e *slowEngine) SendText(ctx context.Context, chatID, text string) error {
	select {
	case <-time.After(10 * time.Second):
		return e.fakeEngine.SendText(ctx, chatID, text)
	case <-ctx.Done():
		return ctx.Err()
	}
}
