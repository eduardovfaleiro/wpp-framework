package wpp

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestPacerSpacesSendsInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		type send struct {
			id int
			at time.Time
		}
		p := newPacer(5*time.Second, 8*time.Second)
		sends := make(chan send, 5)
		start := time.Now()
		for id := range 5 {
			go p.run(t.Context(), func() error {
				sends <- send{id, time.Now()}
				return nil
			})
			synctest.Wait() // garante a ordem de chegada
		}

		previous := <-sends
		if previous.id != 0 || !previous.at.Equal(start) {
			t.Fatalf("first send: id %d after %v, want id 0 right away", previous.id, previous.at.Sub(start))
		}
		for id := 1; id < 5; id++ {
			current := <-sends
			if current.id != id {
				t.Errorf("send %d came in position %d", current.id, id)
			}
			if gap := current.at.Sub(previous.at); gap < 5*time.Second || gap > 8*time.Second {
				t.Errorf("gap of %v, want between 5s and 8s", gap)
			}
			previous = current
		}
	})
}

func TestPacerStopsWaitingWhenCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPacer(time.Minute, time.Minute)
		p.run(t.Context(), func() error { return nil })

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		err := p.run(ctx, func() error {
			t.Error("sent after the context was cancelled")
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v, want DeadlineExceeded", err)
		}

		// A vez precisa ter sido devolvida, senão ninguém mais envia.
		if err := p.run(t.Context(), func() error { return nil }); err != nil {
			t.Errorf("next send: %v", err)
		}
	})
}

func TestPacerAcceptsMinGapAboveMaxGap(t *testing.T) {
	p := newPacer(15*time.Second, 8*time.Second)
	if err := p.run(t.Context(), func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}
