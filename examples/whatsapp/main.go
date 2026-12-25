// Este programa é um agente no WhatsApp real. Por segurança, ele só responde na
// conversa da conta com ela mesma.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/mdp/qrterminal/v3"

	wpp "github.com/eduardovfaleiro/wpp-framework"
	"github.com/eduardovfaleiro/wpp-framework/adapter/redis"
	"github.com/eduardovfaleiro/wpp-framework/adapter/whatsmeow"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	engine, err := whatsmeow.New(ctx, whatsmeow.Config{
		Session: "session.db",
		OnQR:    func(code string) { qrterminal.GenerateHalfBlock(code, qrterminal.L, os.Stdout) },
	})
	if err != nil {
		log.Fatal(err)
	}

	// Com REDIS_ADDR, as mensagens sem resposta sobrevivem a uma queda do programa.
	var cfg wpp.Config
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		store, err := redis.New(ctx, redis.Config{Addr: addr})
		if err != nil {
			log.Fatal(err)
		}
		defer store.Close()
		cfg.Store = store
	}

	fmt.Println("Send a few messages to yourself on WhatsApp, then wait 5 seconds. Send \"file\" to get a document. Ctrl+C to stop.")

	framework := wpp.New(engine, cfg)
	if err := framework.Run(ctx, agent{engine, framework}.reply); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

// agent guarda o que a reply precisa para trabalhar.
type agent struct {
	engine wpp.Engine     // para baixar arquivos
	app    *wpp.Framework // para enviar, no ritmo certo
}

// reply é o cérebro do agente. Aqui entraria a IA.
func (a agent) reply(ctx context.Context, messages []wpp.Message) (string, error) {
	if !messages[0].OwnChat {
		return "", nil // vazio = fica quieto
	}

	text := fmt.Sprintf("I got %d messages together:", len(messages))
	for _, msg := range messages {
		if msg.Text == "file" {
			return "", a.app.SendDocument(ctx, msg.ChatID, "test.txt", []byte("It works!"), "Here is your file")
		}
		if msg.Media != nil { // veio um arquivo junto
			data, err := a.engine.Download(ctx, msg.Media)
			if err != nil {
				return "", err
			}
			text += fmt.Sprintf("\n- %s %s (%d bytes)", msg.Media.Kind, msg.Media.FileName, len(data))
		}
		if msg.Text != "" {
			text += "\n- " + msg.Text
		}
	}
	fmt.Println(text)
	return text, nil
}
