package wpp

import (
	"cmp"
	"context"
	"log"
	"sync"
	"time"
)

const defaultQuietTime = 5 * time.Second

// Config ajusta o Framework. Campos vazios usam o padrão.
type Config struct {
	// QuietTime é quanto silêncio esperar antes de responder um chat (padrão: 5 s).
	QuietTime time.Duration
	// MaxWait é o máximo que a primeira mensagem espera quando o chat não fica
	// quieto (padrão: 6 vezes QuietTime). Se for menor que QuietTime, não há máximo.
	MaxWait time.Duration
}

// Framework recebe as mensagens, espera cada chat ficar quieto e pede a resposta
// ao agente.
type Framework struct {
	engine    Engine
	quietTime time.Duration
	maxWait   time.Duration
	queue     *queue

	mu      sync.Mutex
	waiting map[string][]Message // mensagens de cada chat ainda sem resposta
}

func New(engine Engine, cfg Config) *Framework {
	quietTime := cmp.Or(cfg.QuietTime, defaultQuietTime)
	return &Framework{
		engine:    engine,
		quietTime: quietTime,
		maxWait:   cmp.Or(cfg.MaxWait, 6*quietTime),
		queue:     newQueue(),
		waiting:   map[string][]Message{},
	}
}

// ReplyFunc é a função do agente que decide a resposta. Texto vazio significa
// ficar quieto.
type ReplyFunc func(ctx context.Context, messages []Message) (string, error)

// Run funciona até ctx ser cancelado. Ele chama reply com todas as mensagens que
// o chat mandou em sequência e envia o texto que ela devolver. No mesmo chat, uma
// resposta só começa depois que a anterior termina.
func (f *Framework) Run(ctx context.Context, reply ReplyFunc) error {
	debouncer := NewDebouncerMax(f.quietTime, f.maxWait, func(chatID string) {
		f.queue.add(chatID, func() { f.answer(ctx, chatID, reply) })
	})

	return f.engine.Listen(ctx, func(msg Message) {
		if msg.FromMe && !msg.OwnChat { // o dono da conta falando com outra pessoa
			return
		}
		f.keep(msg)
		debouncer.Touch(msg.ChatID)
	})
}

// answer pede a resposta ao agente e a envia.
func (f *Framework) answer(ctx context.Context, chatID string, reply ReplyFunc) {
	messages := f.take(chatID)
	if len(messages) == 0 { // a resposta anterior já levou todas
		return
	}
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
