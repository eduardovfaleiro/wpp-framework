package redis

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

// newStore usa o Redis de REDIS_TEST_ADDR ou, sem a variável, um de mentira. A chave
// é única por teste, e só ela é apagada no final.
func newStore(t *testing.T) *Store {
	t.Helper()
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		addr = miniredis.RunT(t).Addr()
	}
	s, err := New(t.Context(), Config{Addr: addr, Key: "test:" + t.Name() + time.Now().String()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.client.Del(context.Background(), s.key)
		s.Close()
	})
	return s
}

func TestStoreKeepsMessagesInOrderUntilDeleted(t *testing.T) {
	ctx, s := t.Context(), newStore(t)
	full := wpp.Message{
		ID: "1", ChatID: "ana", SenderName: "Ana", Text: "olá 👋", IsGroup: true, SentAt: time.Unix(1000, 0).UTC(),
		Media: &wpp.Media{Kind: wpp.MediaAudio, Duration: time.Minute, Payload: []byte{0, 255, 1}},
		Quote: &wpp.Quote{ID: "0", Text: "oi"},
	}
	messages := []wpp.Message{full, {ID: "2", ChatID: "ana"}, {ID: "1", ChatID: "bia"}, {ID: "3", ChatID: "ana"}}
	for _, msg := range messages {
		if err := s.Save(ctx, msg); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, messages) {
		t.Fatalf("got  %+v\nwant %+v", got, messages)
	}

	if err := s.Delete(ctx, messages[:2]); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Load(ctx); !reflect.DeepEqual(got, messages[2:]) {
		t.Fatalf("after delete: got %+v", got)
	}
}

func TestSaveTwiceDoesNotDuplicate(t *testing.T) {
	ctx, s := t.Context(), newStore(t)
	for range 2 {
		if err := s.Save(ctx, wpp.Message{ID: "1", ChatID: "ana"}); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.Load(ctx); len(got) != 1 {
		t.Fatalf("got %d messages, want 1", len(got))
	}
}

func TestNewFailsWithoutRedis(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, err := New(ctx, Config{Addr: "127.0.0.1:1"}); err == nil {
		t.Fatal("want an error")
	}
}
