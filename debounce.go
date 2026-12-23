package wpp

import (
	"sync"
	"time"
)

// Debouncer chama fire(key) quando key fica em silêncio por delay. Cada Touch
// reinicia a espera. Com um teto (NewDebouncerMax), dispara também para um chat
// que nunca fica em silêncio.
type Debouncer struct {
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

func NewDebouncer(delay time.Duration, fire func(key string)) *Debouncer {
	return NewDebouncerMax(delay, 0, fire)
}

// NewDebouncerMax dispara delay depois do último Touch, mas no máximo maxWait
// depois do primeiro. Um maxWait menor que delay significa sem teto.
func NewDebouncerMax(delay, maxWait time.Duration, fire func(key string)) *Debouncer {
	if maxWait < delay {
		maxWait = 0
	}
	return &Debouncer{delay: delay, maxWait: maxWait, fire: fire, timers: map[string]*pendingFire{}}
}

// Touch registra atividade em key e reinicia a espera dela.
func (d *Debouncer) Touch(key string) {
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
		if d.timers[key] != p { // trocado por um Touch mais novo, ou cancelado
			d.mu.Unlock()
			return
		}
		delete(d.timers, key)
		d.mu.Unlock()
		d.fire(key)
	})
	d.timers[key] = p
}

// Cancel descarta a chamada pendente de key, se houver.
func (d *Debouncer) Cancel(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.timers[key]; ok {
		p.timer.Stop()
		delete(d.timers, key)
	}
}

// Pending devolve quantas chaves estão esperando.
func (d *Debouncer) Pending() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.timers)
}
