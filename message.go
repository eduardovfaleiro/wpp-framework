package wpp

import "time"

// Message é uma mensagem recebida do WhatsApp.
type Message struct {
	ID         string
	ChatID     string
	SenderID   string // telefone, se conhecido; senão, o ID interno do WhatsApp (LID)
	SenderName string
	Text       string // texto, ou a legenda da mídia
	IsGroup    bool
	FromMe     bool
	OwnChat    bool // conversa da conta conectada com ela mesma
	MentionsMe bool // alguém marcou a conta conectada com @
	SentAt     time.Time
	Media      *Media // nil quando não há arquivo
	Quote      *Quote // nil quando não é uma resposta
}

// MediaKind é o tipo do arquivo anexado a uma mensagem.
type MediaKind string

const (
	MediaImage    MediaKind = "image"
	MediaDocument MediaKind = "document"
	MediaVideo    MediaKind = "video"
	MediaAudio    MediaKind = "audio"
)

// Media descreve o arquivo anexado a uma mensagem. O conteúdo só é baixado por
// Engine.Download.
type Media struct {
	Kind     MediaKind
	MimeType string
	FileName string
	Size     uint64
	Duration time.Duration // só para áudio; 0 quando desconhecida

	// Payload é o que o motor precisa para baixar o arquivo. Só o motor que o
	// criou consegue lê-lo.
	Payload []byte
}

// Quote é a mensagem que está sendo respondida.
type Quote struct {
	ID       string
	SenderID string
	Text     string
	Media    *Media
}
