package wpp

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"strings"
	"time"
)

const (
	defaultQuietTime  = 5 * time.Second
	defaultMinSendGap = 5 * time.Second
	defaultMaxSendGap = 8 * time.Second

	// shutdownTime é quanto esperar, ao encerrar, pelo que já está em andamento.
	shutdownTime = 30 * time.Second
	// sendTimeout impede que um envio travado segure os outros para sempre.
	sendTimeout = 5 * time.Minute
)

// Config ajusta o Framework. Campos vazios usam o padrão.
type Config struct {
	// QuietTime é quanto silêncio esperar antes de responder um chat (padrão: 5 s).
	QuietTime time.Duration
	// MaxWait é o máximo que a primeira mensagem espera quando o chat não fica
	// quieto (padrão: 6 vezes QuietTime). Se for menor que QuietTime, não há máximo.
	MaxWait time.Duration
	// MinSendGap e MaxSendGap são os limites da pausa entre um envio e outro, somando
	// todos os grupos. Cada pausa é sorteada entre os dois (padrão: 5 s a 8 s). A
	// conversa privada não espera a pausa.
	MinSendGap time.Duration
	MaxSendGap time.Duration
	// OnMessage é chamada assim que cada mensagem chega, antes do silêncio. Ela pode
	// alterar a mensagem que a reply vai receber. Com um Store, pode ser chamada de
	// novo para a mesma mensagem, se o programa cair antes da resposta. Opcional.
	OnMessage func(ctx context.Context, msg *Message)
	// Store guarda as mensagens até serem respondidas (padrão: só na memória, e elas
	// se perdem se o programa cair).
	Store Store
}

// Framework recebe as mensagens, espera cada chat ficar quieto e pede a resposta
// ao agente.
type Framework struct {
	engine Engine
	cfg    Config
	queue  *queue
	pacer  *pacer
	inbox  *inbox
}

func New(engine Engine, cfg Config) *Framework {
	cfg.QuietTime = cmp.Or(cfg.QuietTime, defaultQuietTime)
	cfg.MaxWait = cmp.Or(cfg.MaxWait, 6*cfg.QuietTime)
	cfg.MinSendGap = cmp.Or(cfg.MinSendGap, defaultMinSendGap)
	cfg.MaxSendGap = cmp.Or(cfg.MaxSendGap, defaultMaxSendGap)

	return &Framework{
		engine: engine,
		cfg:    cfg,
		queue:  newQueue(),
		pacer:  newPacer(cfg.MinSendGap, cfg.MaxSendGap),
		inbox:  newInbox(cfg.Store),
	}
}

// ReplyFunc é a função do agente que decide a resposta. Texto vazio significa
// ficar quieto. Se ela devolver erro, é chamada de novo com as mesmas mensagens.
type ReplyFunc func(ctx context.Context, messages []Message) (string, error)

// Run funciona até ctx ser cancelado. Ele chama reply com todas as mensagens que
// o chat mandou em sequência e envia o texto que ela devolver. No mesmo chat, uma
// resposta só começa depois que a anterior termina.
//
// Ao ser cancelado, Run termina o envio em andamento antes de voltar. Só pode ser
// chamado uma vez.
func (f *Framework) Run(ctx context.Context, reply ReplyFunc) error {
	debouncer := newDebouncerMax(f.cfg.QuietTime, f.cfg.MaxWait, func(chatID string) {
		f.queue.add(chatID, func() { f.answer(ctx, chatID, reply) })
	})
	receive := func(msg Message) {
		f.queue.add(msg.ChatID, func() {
			f.prepare(ctx, &msg)
			f.inbox.keep(msg)
		})
		debouncer.touch(msg.ChatID)
	}

	unanswered, err := f.inbox.restore(ctx)
	if err != nil {
		return err
	}
	for _, msg := range unanswered {
		receive(msg)
	}

	// A conexão só cai depois que os envios em andamento terminam.
	listenCtx, stopListening := context.WithCancel(context.WithoutCancel(ctx))
	defer stopListening()
	defer context.AfterFunc(ctx, func() {
		f.queue.close(shutdownTime)
		stopListening()
	})()

	err = f.engine.Listen(listenCtx, func(msg Message) {
		if msg.FromMe && !msg.OwnChat { // o dono da conta falando com outra pessoa
			return
		}
		f.inbox.save(ctx, msg)
		receive(msg)
	})
	if ctx.Err() != nil {
		f.inbox.logUnanswered()
		return ctx.Err()
	}
	return err
}

// SendText envia um texto. Nos grupos, espera a vez e a pausa entre os envios. Se
// falhar, tenta de novo algumas vezes antes de devolver o erro.
func (f *Framework) SendText(ctx context.Context, chatID, text string) error {
	return f.send(ctx, chatID, func(ctx context.Context) error {
		return f.engine.SendText(ctx, chatID, text)
	})
}

// SendDocument envia um arquivo, com as mesmas regras de SendText.
func (f *Framework) SendDocument(ctx context.Context, chatID, fileName string, data []byte, caption string) error {
	return f.send(ctx, chatID, func(ctx context.Context) error {
		return f.engine.SendDocument(ctx, chatID, fileName, data, caption)
	})
}

func (f *Framework) send(ctx context.Context, chatID string, do func(context.Context) error) error {
	// Um envio que já começou vai até o fim, mesmo se o programa for encerrado:
	// cortado no meio, não daria para saber se a mensagem chegou.
	attempt := func() error {
		sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
		defer cancel()
		return do(sendCtx)
	}
	return retry(ctx, "send to "+chatID, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if isGroup(chatID) {
			return f.pacer.run(ctx, attempt)
		}
		return attempt()
	})
}

// isGroup reconhece o ID de um grupo. O final "@g.us" é do próprio WhatsApp, igual
// em qualquer motor.
func isGroup(chatID string) bool {
	return strings.HasSuffix(chatID, "@g.us")
}

// prepare entrega a mensagem ao OnMessage do agente.
func (f *Framework) prepare(ctx context.Context, msg *Message) {
	if f.cfg.OnMessage == nil || ctx.Err() != nil {
		return
	}
	runSafely(msg.ChatID, func() { f.cfg.OnMessage(ctx, msg) })
}

// answer pede a resposta ao agente e a envia.
func (f *Framework) answer(ctx context.Context, chatID string, reply ReplyFunc) {
	if ctx.Err() != nil { // encerrando
		return
	}
	messages := f.inbox.take(chatID)
	if len(messages) == 0 { // a resposta anterior já levou todas
		return
	}
	text, err := askAgent(ctx, chatID, messages, reply)
	if err == nil && text != "" { // texto vazio: o agente preferiu não responder
		err = f.SendText(ctx, chatID, text)
	}
	if err != nil {
		if ctx.Err() != nil { // encerrado antes de responder: ficam para o próximo início
			f.inbox.keep(messages...)
			return
		}
		log.Printf("no answer to %s: %v", chatID, err)
	}
	f.inbox.forget(ctx, messages)
}

// askAgent chama a reply, de novo se ela falhar.
func askAgent(ctx context.Context, chatID string, messages []Message, reply ReplyFunc) (text string, err error) {
	err = retry(ctx, "reply to "+chatID, func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("panic: %v", p)
			}
		}()
		text, err = reply(ctx, messages)
		return err
	})
	return text, err
}
