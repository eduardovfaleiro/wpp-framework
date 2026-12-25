package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

// personality diz à IA quem ela é e o que ela sabe. É o que muda de um agente para outro.
const personality = `Você é o atendente da Padaria Sol, em um chat de WhatsApp.
Responda em português do Brasil, em até 3 frases curtas, sem markdown.

O que você sabe:
- Abrimos de terça a domingo, das 7h às 19h.
- Pão francês: R$ 18 o quilo.
- Bolo de cenoura: R$ 45, por encomenda, com 1 dia de antecedência.

Se não souber algo, não invente: diga que vai confirmar com a equipe.`

// historyLimit é quantas mensagens de cada conversa a IA relê. Quanto mais, mais ela
// lembra e mais demora.
const historyLimit = 20

// chatModel é a IA: recebe a conversa e devolve a próxima fala. Para trocar de IA,
// basta outro tipo com este método.
type chatModel interface {
	chat(ctx context.Context, conversation []turn) (string, error)
}

// turn é uma fala da conversa.
type turn struct {
	Role    string `json:"role"` // "system", "user" (a pessoa) ou "assistant" (a IA)
	Content string `json:"content"`
}

type agent struct {
	app *wpp.Framework
	ai  chatModel

	mu      sync.Mutex
	history map[string][]turn // conversa de cada chat; some quando o programa fecha
}

func newAgent(app *wpp.Framework, ai chatModel) *agent {
	return &agent{app: app, ai: ai, history: map[string][]turn{}}
}

func (a *agent) reply(ctx context.Context, messages []wpp.Message) (string, error) {
	if !allowed(messages[0]) {
		return "", nil // vazio = fica quieto
	}
	chatID := messages[0].ChatID
	stop := a.app.Typing(ctx, chatID)
	defer stop()

	question := turn{Role: "user", Content: textOf(messages)}
	past := a.recall(chatID)
	answer, err := a.ai.chat(ctx, slices.Concat([]turn{{Role: "system", Content: personality}}, past, []turn{question}))
	if err != nil {
		return "", err // o framework chama a reply de novo
	}
	// Só guarda depois de dar certo: uma nova tentativa não repete a pergunta.
	a.remember(chatID, question, turn{Role: "assistant", Content: answer})
	return answer, nil
}

func (a *agent) recall(chatID string) []turn {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.history[chatID])
}

func (a *agent) remember(chatID string, turns ...turn) {
	a.mu.Lock()
	defer a.mu.Unlock()
	history := append(a.history[chatID], turns...)
	a.history[chatID] = history[max(0, len(history)-historyLimit):]
}

// textOf junta as mensagens em uma fala só. A IA não vê os arquivos, só sabe que vieram.
func textOf(messages []wpp.Message) string {
	var lines []string
	for _, msg := range messages {
		if msg.Media != nil {
			lines = append(lines, "[enviou um arquivo que você não consegue abrir: "+string(msg.Media.Kind)+"]")
		}
		if msg.Text != "" {
			lines = append(lines, msg.Text)
		}
	}
	return strings.Join(lines, "\n")
}

// allowed diz se o agente pode responder a esta mensagem.
func allowed(msg wpp.Message) bool {
	phone := os.Getenv("TEST_PHONE")
	return msg.OwnChat || phone != "" && !msg.IsGroup && msg.SenderID == phone+"@s.whatsapp.net"
}
