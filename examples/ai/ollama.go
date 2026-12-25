package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	// ollamaTimeout é quanto esperar por uma resposta, contando carregar o modelo.
	ollamaTimeout = 3 * time.Minute
	// keepAlive é quanto tempo o modelo fica na memória sem uso. Carregar de novo demora.
	keepAlive = "30m"
	// contextSize é o tamanho máximo da conversa, em tokens (pedaços de palavra).
	contextSize = 8192
)

// ollama conversa com um modelo que roda no próprio computador.
type ollama struct {
	url   string
	model string
}

// load põe o modelo na memória, para a primeira resposta não demorar.
func (o *ollama) load(ctx context.Context) error {
	_, err := o.request(ctx, []turn{}) // sem mensagens, o Ollama só carrega o modelo
	return err
}

func (o *ollama) chat(ctx context.Context, conversation []turn) (string, error) {
	answer, err := o.request(ctx, conversation)
	if err == nil && answer == "" {
		return "", errors.New("ollama: empty answer")
	}
	return answer, err
}

func (o *ollama) request(ctx context.Context, conversation []turn) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, ollamaTimeout)
	defer cancel()

	body, err := json.Marshal(map[string]any{
		"model":      o.model,
		"messages":   conversation,
		"stream":     false, // a resposta vem inteira, de uma vez
		"think":      false, // sem raciocínio longo antes: no WhatsApp, rapidez importa mais
		"keep_alive": keepAlive,
		"options":    map[string]any{"num_ctx": contextSize},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ollama: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		Message turn   `json:"message"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("ollama: %s: %w", resp.Status, err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ollama: %s: %s", resp.Status, result.Error)
	}
	return strings.TrimSpace(result.Message.Content), nil
}
