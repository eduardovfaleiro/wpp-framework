// Este programa é um agente no WhatsApp real que responde com uma IA rodando no
// próprio computador, pelo Ollama. Por segurança, ele só responde na conversa da conta
// com ela mesma e, se TEST_PHONE estiver definida, na conversa privada com aquele
// número (só dígitos, com código do país).
package main

import (
	"cmp"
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

	ai := &ollama{
		url:   cmp.Or(os.Getenv("OLLAMA_URL"), "http://localhost:11434"),
		model: cmp.Or(os.Getenv("OLLAMA_MODEL"), "gemma4:26b-a4b-it-qat"),
	}
	fmt.Printf("Loading %s. The first time can take a minute...\n", ai.model)
	if err := ai.load(ctx); err != nil {
		log.Fatal(err)
	}

	engine, err := whatsmeow.New(ctx, whatsmeow.Config{
		Session: "session.db",
		OnQR:    func(code string) { qrterminal.GenerateHalfBlock(code, qrterminal.L, os.Stdout) },
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Ready. Send a message to yourself on WhatsApp. Ctrl+C to stop.")

	framework := wpp.New(engine, wpp.Config{})
	if err := framework.Run(ctx, newAgent(framework, ai).reply); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
