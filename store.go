package wpp

import "context"

// Store guarda as mensagens até elas serem respondidas. Assim, se o programa cair,
// elas voltam no próximo início.
type Store interface {
	// Save guarda uma mensagem. Salvar a mesma de novo não a duplica.
	Save(ctx context.Context, msg Message) error
	// Delete apaga mensagens já respondidas.
	Delete(ctx context.Context, messages []Message) error
	// Load devolve as mensagens guardadas, na ordem de chegada.
	Load(ctx context.Context) ([]Message, error)
}
