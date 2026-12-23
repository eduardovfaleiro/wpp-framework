package wpp

import (
	"context"
	"log"
	"sync"
	"time"
)

// quietTime é quanto silêncio esperar antes de responder um chat.
const quietTime = 5 * time.Second

// Framework recebe as mensagens, espera cada chat ficar quieto e pede a resposta
// ao agente.
type Framework struct {
	engine Engine

	mu      sync.Mutex
	waiting map[string][]Message // mensagens de cada chat ainda sem resposta
}

func New(engine Engine) *Framework {
	return &Framework{engine: engine, waiting: map[string][]Message{}}
}

// Run funciona até ctx ser cancelado. Ele chama reply com todas as mensagens que
// o chat mandou em sequência e envia o texto que ela devolver.
func (f *Framework) Run(ctx context.Context, reply func(context.Context, []Message) (string, error)) error {
	debouncer := NewDebouncer(quietTime, func(chatID string) {
		messages := f.take(chatID)

		text, err := reply(ctx, messages)
		if err != nil {
			log.Printf("reply to %s: %v", chatID, err)
			return
		}
		if text == "" { // o agente preferiu não responder
			return
		}
		if err := f.engine.SendText(ctx, chatID, text); err != nil {
			log.Printf("send to %s: %v", chatID, err)
		}
	})

	return f.engine.Listen(ctx, func(msg Message) {
		if msg.FromMe && !msg.OwnChat { // o dono da conta falando com outra pessoa
			return
		}
		f.keep(msg)
		debouncer.Touch(msg.ChatID)
	})
}

// keep guarda a mensagem até o chat ficar quieto.
func (f *Framework) keep(msg Message) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waiting[msg.ChatID] = append(f.waiting[msg.ChatID], msg)
}

// take devolve as mensagens guardadas do chat e esvazia a lista.
func (f *Framework) take(chatID string) []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	messages := f.waiting[chatID]
	delete(f.waiting, chatID)
	return messages
}
