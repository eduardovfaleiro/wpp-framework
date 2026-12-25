package whatsmeow

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

func newEngine(t *testing.T, path string) *Engine {
	t.Helper()
	e, err := New(context.Background(), Config{Session: path})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestNewCreatesAndReopensSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.db")
	for range 2 {
		if e := newEngine(t, path); e.client.Store.ID != nil {
			t.Fatal("a new session should not be paired")
		}
	}
}

func TestListenWithoutPairingNeedsOnQR(t *testing.T) {
	e := newEngine(t, filepath.Join(t.TempDir(), "session.db"))
	if err := e.Listen(context.Background(), func(wpp.Message) {}); err == nil {
		t.Fatal("want an error: nobody could see the QR code")
	}
}

func TestSendToInvalidChatIsRefused(t *testing.T) {
	e := newEngine(t, filepath.Join(t.TempDir(), "session.db"))
	for _, chatID := range []string{"", "not-a-chat", "a.b.c@s.whatsapp.net"} {
		if err := e.SendText(context.Background(), chatID, "hi"); !errors.Is(err, wpp.ErrSendRefused) {
			t.Errorf("text to %q: got %v, want ErrSendRefused", chatID, err)
		}
		if err := e.SendDocument(context.Background(), chatID, "a.pdf", nil, ""); !errors.Is(err, wpp.ErrSendRefused) {
			t.Errorf("document to %q: got %v, want ErrSendRefused", chatID, err)
		}
		if err := e.SetTyping(context.Background(), chatID, true); !errors.Is(err, wpp.ErrSendRefused) {
			t.Errorf("typing in %q: got %v, want ErrSendRefused", chatID, err)
		}
	}
}

func TestMimeType(t *testing.T) {
	for name, want := range map[string]string{
		"report.pdf":  "application/pdf",
		"photo.JPG":   "image/jpeg",
		"noextension": "application/octet-stream",
	} {
		if got := mimeType(name); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}
}

func TestDownloadWithoutFile(t *testing.T) {
	e := newEngine(t, filepath.Join(t.TempDir(), "session.db"))
	for _, media := range []*wpp.Media{nil, {Kind: wpp.MediaImage}} {
		if _, err := e.Download(context.Background(), media); err == nil {
			t.Errorf("%+v: want an error", media)
		}
	}
}
