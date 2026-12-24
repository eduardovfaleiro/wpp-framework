// Este programa é o agente. Ele importa o framework e escreve só a função reply.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fmt.Println("Type a few messages in a row, then wait 5 seconds. Ctrl+C to stop.")

	app := wpp.New(terminal{}, wpp.Config{}) // para usar o WhatsApp, só esta linha muda
	app.Run(ctx, reply)
}

// reply é o cérebro do agente. O framework chama esta função quando a pessoa
// termina de escrever. Aqui entraria a IA.
func reply(ctx context.Context, messages []wpp.Message) (string, error) {
	text := fmt.Sprintf("I got %d messages together:", len(messages))
	for _, msg := range messages {
		text += "\n  - " + msg.Text
	}
	return text, nil
}
