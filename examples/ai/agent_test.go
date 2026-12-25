package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

// silentEngine é um motor que não faz nada.
type silentEngine struct{ wpp.Engine }

func (silentEngine) SetTyping(context.Context, string, bool) error { return nil }

// fakeAI anota cada conversa que recebe e responde sempre igual.
type fakeAI struct {
	conversations [][]turn
	err           error
}

func (f *fakeAI) chat(_ context.Context, conversation []turn) (string, error) {
	f.conversations = append(f.conversations, conversation)
	return "ok", f.err
}

func ask(a *agent, chatID string, texts ...string) (string, error) {
	var messages []wpp.Message
	for _, text := range texts {
		messages = append(messages, wpp.Message{ChatID: chatID, Text: text, OwnChat: true})
	}
	return a.reply(context.Background(), messages)
}

func TestReplyRemembersEachChat(t *testing.T) {
	ai := &fakeAI{}
	a := newAgent(wpp.New(silentEngine{}, wpp.Config{}), ai)

	ai.err = errors.New("down")
	if _, err := ask(a, "ana", "oi"); err == nil {
		t.Fatal("want an error, so the framework tries again")
	}
	ai.err = nil
	ask(a, "ana", "oi", "tudo bem?")
	ask(a, "bia", "olá")
	ask(a, "ana", "tchau")

	system := turn{"system", personality}
	for i, want := range [][]turn{
		{system, {"user", "oi"}},
		{system, {"user", "oi\ntudo bem?"}}, // a tentativa que falhou não ficou no histórico
		{system, {"user", "olá"}},
		{system, {"user", "oi\ntudo bem?"}, {"assistant", "ok"}, {"user", "tchau"}},
	} {
		if !reflect.DeepEqual(ai.conversations[i], want) {
			t.Errorf("conversation %d: got %v, want %v", i, ai.conversations[i], want)
		}
	}

	for range historyLimit {
		ask(a, "ana", "mais uma")
	}
	if got := len(a.recall("ana")); got != historyLimit {
		t.Errorf("remembers %d turns, want %d", got, historyLimit)
	}
}

func TestReplyOnlyToAllowedChats(t *testing.T) {
	t.Setenv("TEST_PHONE", "5500000000001")
	for name, test := range map[string]struct {
		msg  wpp.Message
		want string
	}{
		"own chat":         {wpp.Message{OwnChat: true}, "ok"},
		"test phone":       {wpp.Message{SenderID: "5500000000001@s.whatsapp.net"}, "ok"},
		"same, in a group": {wpp.Message{SenderID: "5500000000001@s.whatsapp.net", IsGroup: true}, ""},
		"someone else":     {wpp.Message{SenderID: "5500000000002@s.whatsapp.net"}, ""},
	} {
		a := newAgent(wpp.New(silentEngine{}, wpp.Config{}), &fakeAI{})
		if got, err := a.reply(t.Context(), []wpp.Message{test.msg}); got != test.want || err != nil {
			t.Errorf("%s: got %q and %v, want %q", name, got, err, test.want)
		}
	}
}

func TestOllama(t *testing.T) {
	status, answer := http.StatusOK, `{"message":{"role":"assistant","content":" oi! \n"}}`
	var sent struct {
		Model    string
		Messages []turn
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&sent)
		w.WriteHeader(status)
		w.Write([]byte(answer))
	}))
	defer server.Close()
	ai := &ollama{url: server.URL, model: "m"}

	got, err := ai.chat(t.Context(), []turn{{"user", "oi"}})
	if got != "oi!" || err != nil {
		t.Errorf("got %q and %v", got, err)
	}
	if sent.Model != "m" || !reflect.DeepEqual(sent.Messages, []turn{{"user", "oi"}}) {
		t.Errorf("sent %+v", sent)
	}

	answer = `{"message":{"role":"assistant","content":""}}`
	if _, err := ai.chat(t.Context(), nil); err == nil {
		t.Error("an empty answer should be an error")
	}
	status, answer = http.StatusNotFound, `{"error":"model 'm' not found"}`
	if err := ai.load(t.Context()); err == nil || !strings.Contains(err.Error(), "model 'm' not found") {
		t.Errorf("got %v, want the reason given by ollama", err)
	}
}
