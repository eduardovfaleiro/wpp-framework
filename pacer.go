package wpp

import (
	"context"
	"math/rand/v2"
	"time"
)

// pacer dita o ritmo dos envios nos grupos: um por vez, por ordem de chegada e com
// uma pausa entre eles. Isso reduz o risco de o WhatsApp banir o número.
type pacer struct {
	minGap time.Duration
	maxGap time.Duration
	turn   chan struct{} // a vez: só cabe um
	next   time.Time     // quando o próximo pode sair; só mexe quem tem a vez
}

func newPacer(minGap, maxGap time.Duration) *pacer {
	return &pacer{
		minGap: minGap,
		maxGap: max(minGap, maxGap),
		turn:   make(chan struct{}, 1),
	}
}

// run espera a vez e a pausa, e então chama do. Se ctx for cancelado durante a
// espera, do não é chamada.
func (p *pacer) run(ctx context.Context, do func() error) error {
	select {
	case p.turn <- struct{}{}: // pegou a vez
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-p.turn }() // devolve a vez no final

	select {
	case <-time.After(time.Until(p.next)): // esperou a pausa
	case <-ctx.Done():
		return ctx.Err()
	}

	err := do()
	gap := p.minGap + rand.N(p.maxGap-p.minGap+1) // sorteia entre minGap e maxGap
	p.next = time.Now().Add(gap)
	return err
}
