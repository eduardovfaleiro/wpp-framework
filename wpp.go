// Package wpp liga um motor de WhatsApp a um agente de IA.
package wpp

import (
	"context"
	"errors"
)

// ErrSendRefused indica que o WhatsApp nunca vai aceitar esta mensagem (chat
// inválido ou conta fora do grupo), então tentar de novo é inútil.
var ErrSendRefused = errors.New("whatsapp refused the message")

// Engine recebe e envia mensagens do WhatsApp.
type Engine interface {
	// Listen conecta e chama handle a cada mensagem, até ctx ser cancelado.
	Listen(ctx context.Context, handle func(Message)) error
	Send(ctx context.Context, chatID, text string) error
	// Download devolve o conteúdo de um arquivo recebido.
	Download(ctx context.Context, media *Media) ([]byte, error)
}

// Agent decide o que responder.
type Agent interface {
	Reply(ctx context.Context, messages []Message) (string, error)
}
