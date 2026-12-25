package wpp

import (
	"sync"
	"time"
)

// debouncer chama fire(key) quando key fica em silêncio por delay. Cada touch
// reinicia a espera. Com um teto (newDebouncerMax), dispara também para um chat
// que nunca fica em silêncio.
type debouncer struct {
	delay   time.Duration
	maxWait time.Duration // 0 = sem teto
	fire    func(key string)

	mu     sync.Mutex
	timers map[string]*pendingFire
}

// pendingFire é uma chamada agendada a fire.
type pendingFire struct {
	timer *time.Timer
	first time.Time // quando a espera começou
}

func newDebouncer(delay time.Duration, fire func(key string)) *debouncer {
	return newDebouncerMax(delay, 0, fire)
}

// newDebouncerMax dispara delay depois do último touch, mas no máximo maxWait
// depois do primeiro. Um maxWait menor que delay significa sem teto.
func newDebouncerMax(delay, maxWait time.Duration, fire func(key string)) *debouncer {
	if maxWait < delay {
		maxWait = 0
	}
	return &debouncer{delay: delay, maxWait: maxWait, fire: fire, timers: map[string]*pendingFire{}}
}

// touch registra atividade em key e reinicia a espera dela.
func (d *debouncer) touch(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now()
	first := now
	if p, ok := d.timers[key]; ok {
		p.timer.Stop()
		first = p.first
	}

	wait := d.delay
	if d.maxWait > 0 {
		left := first.Add(d.maxWait).Sub(now)
		wait = max(min(wait, left), 0)
	}

	p := &pendingFire{first: first}
	p.timer = time.AfterFunc(wait, func() {
		d.mu.Lock()
		if d.timers[key] != p { // trocado por um touch mais novo, ou cancelado
			d.mu.Unlock()
			return
		}
		delete(d.timers, key)
		d.mu.Unlock()
		d.fire(key)
	})
	d.timers[key] = p
}

// cancel descarta a chamada pendente de key, se houver.
func (d *debouncer) cancel(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.timers[key]; ok {
		p.timer.Stop()
		delete(d.timers, key)
	}
}

// pending devolve quantas chaves estão esperando.
func (d *debouncer) pending() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.timers)
}
