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

	fmt.Println("Send a few messages to yourself on WhatsApp, then wait 5 seconds. Ctrl+C to stop.")

	app := wpp.New(engine)
	if err := app.Run(ctx, reply); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

// reply é o cérebro do agente. Aqui entraria a IA.
func reply(ctx context.Context, messages []wpp.Message) (string, error) {
	if !messages[0].OwnChat {
		return "", nil // vazio = fica quieto
	}

	text := fmt.Sprintf("I got %d messages together:", len(messages))
	for _, msg := range messages {
		text += "\n- " + msg.Text
	}
	fmt.Println(text)
	return text, nil
}
