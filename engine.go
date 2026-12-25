// Package wpp liga um motor de WhatsApp a um agente de IA.
package wpp

import (
	"context"
	"errors"
)

// ErrSendRefused indica que o WhatsApp nunca vai aceitar esta mensagem (chat
// inválido ou conta fora do grupo), então tentar de novo é inútil.
var ErrSendRefused = errors.New("whatsapp refused the message")

// ErrFileTooLarge indica que o arquivo passa do limite de download do motor.
var ErrFileTooLarge = errors.New("file too large")

// Engine recebe e envia mensagens do WhatsApp. Os envios e o Download podem ser
// chamados por vários chats ao mesmo tempo.
type Engine interface {
	// Listen conecta e chama handle a cada mensagem, até ctx ser cancelado.
	Listen(ctx context.Context, handle func(Message)) error
	SendText(ctx context.Context, chatID, text string) error
	// SendDocument envia um arquivo com uma legenda, que pode ser vazia.
	SendDocument(ctx context.Context, chatID, fileName string, data []byte, caption string) error
	// Download devolve o conteúdo de um arquivo recebido, ou ErrFileTooLarge.
	Download(ctx context.Context, media *Media) ([]byte, error)
}
