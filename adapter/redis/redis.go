// Package redis guarda no Redis as mensagens que ainda não foram respondidas.
package redis

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	goredis "github.com/redis/go-redis/v9"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

// Não compila se Store deixar de cumprir a interface.
var _ wpp.Store = (*Store)(nil)

// Config diz onde está o Redis.
type Config struct {
	Addr     string // padrão: "localhost:6379"
	Password string
	DB       int
	// Key é onde as mensagens ficam (padrão: "wpp:unanswered"). Agentes que dividem o
	// mesmo Redis precisam de chaves diferentes, senão um responde pelo outro.
	Key string
}

// Store guarda as mensagens em um hash do Redis, uma por campo.
type Store struct {
	client *goredis.Client
	key    string
}

// entry é o que fica gravado de cada mensagem.
type entry struct {
	SavedAt time.Time // o hash não tem ordem; é isto que a mantém
	Message wpp.Message
}

// New conecta ao Redis e confere se ele responde.
func New(ctx context.Context, cfg Config) (*Store, error) {
	client := goredis.NewClient(&goredis.Options{
		Addr:     cmp.Or(cfg.Addr, "localhost:6379"),
		Password: cfg.Password,
		DB:       cfg.DB,
	})
	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return nil, fmt.Errorf("connect to redis: %w", err)
	}
	return &Store{client: client, key: cmp.Or(cfg.Key, "wpp:unanswered")}, nil
}

// Close encerra a conexão.
func (s *Store) Close() error { return s.client.Close() }

// Save guarda a mensagem. Salvar a mesma de novo não a duplica.
func (s *Store) Save(ctx context.Context, msg wpp.Message) error {
	value, err := json.Marshal(entry{SavedAt: time.Now(), Message: msg})
	if err != nil {
		return err
	}
	return s.client.HSet(ctx, s.key, field(msg), value).Err()
}

// Delete apaga mensagens já respondidas.
func (s *Store) Delete(ctx context.Context, messages []wpp.Message) error {
	if len(messages) == 0 {
		return nil
	}
	fields := make([]string, len(messages))
	for i, msg := range messages {
		fields[i] = field(msg)
	}
	return s.client.HDel(ctx, s.key, fields...).Err()
}

// Load devolve as mensagens guardadas, na ordem de chegada.
func (s *Store) Load(ctx context.Context) ([]wpp.Message, error) {
	values, err := s.client.HGetAll(ctx, s.key).Result()
	if err != nil {
		return nil, err
	}
	entries := make([]entry, 0, len(values))
	for field, value := range values {
		var e entry
		if err := json.Unmarshal([]byte(value), &e); err != nil {
			return nil, fmt.Errorf("read message %s: %w", field, err)
		}
		entries = append(entries, e)
	}
	slices.SortFunc(entries, func(a, b entry) int { return a.SavedAt.Compare(b.SavedAt) })

	messages := make([]wpp.Message, len(entries))
	for i, e := range entries {
		messages[i] = e.Message
	}
	return messages, nil
}

// field identifica a mensagem. O ID do WhatsApp só é único dentro do chat.
func field(msg wpp.Message) string { return msg.ChatID + "/" + msg.ID }
