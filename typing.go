package wpp

import (
	"context"
	"log"
	"time"
)

const (
	// typingRenewal é de quanto em quanto tempo o "digitando..." é renovado: o WhatsApp
	// o apaga sozinho depois de alguns segundos.
	typingRenewal = 8 * time.Second
	// typingTimeout é quanto esperar por cada aviso ao WhatsApp.
	typingTimeout = 5 * time.Second
)

// Typing mostra "digitando..." no chat até stop ser chamada. Chame dentro da reply,
// só depois de decidir que vai responder:
//
//	stop := framework.Typing(ctx, chatID)
//	defer stop()
//
// Se o aviso falhar, o erro só vai para o log: a resposta importa mais.
func (f *Framework) Typing(ctx context.Context, chatID string) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			f.setTyping(ctx, chatID, true)
			select {
			case <-time.After(typingRenewal):
			case <-ctx.Done():
				f.setTyping(context.WithoutCancel(ctx), chatID, false)
				return
			}
		}
	}()
	return func() {
		cancel()
		<-done // o "digitando..." some antes de a resposta sair
	}
}

func (f *Framework) setTyping(ctx context.Context, chatID string, typing bool) {
	ctx, cancel := context.WithTimeout(ctx, typingTimeout)
	defer cancel()
	if err := f.engine.SetTyping(ctx, chatID, typing); err != nil && ctx.Err() != context.Canceled {
		log.Printf("typing in %s: %v", chatID, err)
	}
}
