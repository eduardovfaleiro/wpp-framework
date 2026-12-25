package wpp

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

// storeTimeout é quanto esperar pelo Store.
const storeTimeout = 5 * time.Second

// inbox guarda as mensagens que ainda não foram respondidas: na memória e, se houver
// um Store, também nele.
type inbox struct {
	store Store // nil: só na memória

	mu      sync.Mutex
	waiting map[string][]Message // mensagens de cada chat ainda sem resposta
}

func newInbox(store Store) *inbox {
	return &inbox{store: store, waiting: map[string][]Message{}}
}

// restore devolve as mensagens que ficaram sem resposta na última execução.
func (i *inbox) restore(ctx context.Context) ([]Message, error) {
	if i.store == nil {
		return nil, nil
	}
	messages, err := i.store.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load unanswered messages: %w", err)
	}
	if len(messages) > 0 {
		log.Printf("%d unanswered messages restored", len(messages))
	}
	return messages, nil
}

// save guarda a mensagem no Store. Se ele estiver fora do ar, a mensagem segue só na
// memória: responder importa mais.
func (i *inbox) save(ctx context.Context, msg Message) {
	if i.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancel()
	if err := i.store.Save(ctx, msg); err != nil {
		log.Printf("message %s not stored: %v", msg.ID, err)
	}
}

// keep guarda as mensagens até o chat ficar quieto.
func (i *inbox) keep(messages ...Message) {
	i.mu.Lock()
	defer i.mu.Unlock()
	chatID := messages[0].ChatID
	i.waiting[chatID] = append(i.waiting[chatID], messages...)
}

// take devolve as mensagens guardadas do chat e esvazia a lista. No Store elas ficam
// até forget.
func (i *inbox) take(chatID string) []Message {
	i.mu.Lock()
	defer i.mu.Unlock()
	messages := i.waiting[chatID]
	delete(i.waiting, chatID)
	return messages
}

// forget apaga do Store as mensagens já resolvidas.
func (i *inbox) forget(ctx context.Context, messages []Message) {
	if i.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancel()
	if err := i.store.Delete(ctx, messages); err != nil {
		log.Printf("answered messages not deleted from the store: %v", err)
	}
}

// logUnanswered avisa, ao encerrar, quantas mensagens ficaram sem resposta.
func (i *inbox) logUnanswered() {
	i.mu.Lock()
	defer i.mu.Unlock()
	count := 0
	for _, messages := range i.waiting {
		count += len(messages)
	}
	switch {
	case count == 0:
	case i.store == nil:
		log.Printf("%d messages lost without an answer (no Store configured)", count)
	default:
		log.Printf("%d messages will be answered on the next start", count)
	}
}
