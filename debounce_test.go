package wpp

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// O synctest roda cada teste com um relógio falso: as esperas abaixo são instantâneas e exatas.

func TestDebouncerGroupsBursts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var fired atomic.Int32
		d := NewDebouncer(5*time.Second, func(string) { fired.Add(1) })

		for range 5 {
			d.Touch("chat")
			time.Sleep(2 * time.Second)
		}
		synctest.Wait()
		if fired.Load() != 0 {
			t.Fatal("fired during the burst")
		}

		time.Sleep(10 * time.Second)
		synctest.Wait()
		if n := fired.Load(); n != 1 {
			t.Fatalf("fired %d times, want 1", n)
		}
		if n := d.Pending(); n != 0 {
			t.Fatalf("%d keys still pending", n)
		}
	})
}

func TestDebouncerCancelKeepsOtherKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fired := make(chan string, 2)
		d := NewDebouncer(5*time.Second, func(key string) { fired <- key })

		d.Touch("a")
		d.Touch("b")
		d.Cancel("a")

		time.Sleep(10 * time.Second)
		synctest.Wait()
		if len(fired) != 1 {
			t.Fatalf("fired %d times, want 1", len(fired))
		}
		if key := <-fired; key != "b" {
			t.Fatalf("fired for %q, want b", key)
		}
	})
}

func TestDebouncerMaxFiresWithoutAPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var fired atomic.Int32
		d := NewDebouncerMax(5*time.Second, 11*time.Second, func(string) { fired.Add(1) })

		for range 10 { // 20 segundos sem nenhuma pausa de 5
			d.Touch("chat")
			time.Sleep(2 * time.Second)
		}
		synctest.Wait()
		if n := fired.Load(); n != 1 {
			t.Fatalf("fired %d times during the conversation, want 1", n)
		}

		time.Sleep(10 * time.Second)
		synctest.Wait()
		if n := fired.Load(); n != 2 {
			t.Fatalf("fired %d times in total, want 2", n)
		}
	})
}

func TestDebouncerMaxShorterThanDelayIsIgnored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var fired atomic.Int32
		d := NewDebouncerMax(5*time.Second, time.Second, func(string) { fired.Add(1) })

		d.Touch("chat")
		time.Sleep(4 * time.Second)
		synctest.Wait()
		if fired.Load() != 0 {
			t.Fatal("fired before the delay")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if n := fired.Load(); n != 1 {
			t.Fatalf("fired %d times, want 1", n)
		}
	})
}
