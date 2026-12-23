package wpp

import (
	"context"
	"time"
)

type Message struct {
	ID         string
	ChatID     string
	SenderID   string
	SenderName string
	Text       string
	IsGroup    bool
	FromMe     bool
	SentAt     time.Time
}

type Engine interface {
	Listen(ctx context.Context, handle func(Message)) error
	Send(ctx context.Context, chatID, text string) error
}

type Agent interface {
	Reply(ctx context.Context, messages []Message) (string, error)
}
