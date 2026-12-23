package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

// terminal finge ser o WhatsApp: o que você digita é a mensagem do cliente.
type terminal struct{}

func (terminal) Listen(ctx context.Context, handle func(wpp.Message)) error {
	go func() {
		lines := bufio.NewScanner(os.Stdin)
		for lines.Scan() {
			handle(wpp.Message{ChatID: "terminal", Text: lines.Text()})
		}
	}()
	<-ctx.Done()
	return ctx.Err()
}

func (terminal) SendText(ctx context.Context, chatID, text string) error {
	fmt.Println("AGENT:", text)
	return nil
}

func (terminal) SendDocument(ctx context.Context, chatID, fileName string, data []byte, caption string) error {
	fmt.Printf("AGENT: [file %s, %d bytes] %s\n", fileName, len(data), caption)
	return nil
}

func (terminal) Download(ctx context.Context, media *wpp.Media) ([]byte, error) {
	return nil, errors.New("the terminal has no files")
}
