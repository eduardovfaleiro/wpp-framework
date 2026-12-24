package wpp

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestQueueRunsOneChatInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue()
		events := make(chan string, 10)
		for _, name := range []string{"1", "2", "3"} {
			q.add("ana", func() {
				events <- "start " + name
				time.Sleep(time.Second)
				events <- "end " + name
			})
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		close(events)

		var got []string
		for event := range events {
			got = append(got, event)
		}
		want := []string{"start 1", "end 1", "start 2", "end 2", "start 3", "end 3"}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
}

func TestQueueSlowChatDoesNotBlockOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue()
		start := time.Now()
		done := make(chan time.Duration, 1)

		q.add("slow", func() { time.Sleep(time.Hour) })
		q.add("fast", func() { done <- time.Since(start) })

		if waited := <-done; waited != 0 {
			t.Fatalf("the fast chat waited %v", waited)
		}
		time.Sleep(2 * time.Hour) // deixa o chat lento terminar
	})
}

func TestQueueSurvivesPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue()
		done := make(chan bool, 1)

		q.add("ana", func() { panic("boom") })
		q.add("ana", func() { done <- true })
		<-done
	})
}

func TestQueueForgetsIdleChats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue()
		q.add("ana", func() {})
		synctest.Wait()

		q.mu.Lock()
		defer q.mu.Unlock()
		if len(q.waiting) != 0 {
			t.Fatalf("%d chats still in memory", len(q.waiting))
		}
	})
}
