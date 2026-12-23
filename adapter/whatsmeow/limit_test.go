package whatsmeow

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

func TestLimitedHTTPClientStopsLargeFiles(t *testing.T) {
	const maxSize = 1000
	for name, test := range map[string]struct {
		size     int
		tooLarge bool
	}{
		"at the limit":   {maxSize, false},
		"over the limit": {maxSize + encryptionOverhead + 1, true},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Write(make([]byte, test.size))
		}))
		resp, err := limitedHTTPClient(maxSize).Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(resp.Body)
		resp.Body.Close()
		server.Close()

		if _, got := errors.AsType[*http.MaxBytesError](err); got != test.tooLarge {
			t.Errorf("%s: too large = %v, want %v (err: %v)", name, got, test.tooLarge, err)
		}
	}
}

func TestDownloadRefusesLargeFiles(t *testing.T) {
	ctx := context.Background()
	for name, test := range map[string]struct {
		limit, size uint64
	}{
		"default limit": {0, defaultMaxFileSize + 1},
		"custom limit":  {10, 11},
	} {
		e, err := New(ctx, Config{Session: filepath.Join(t.TempDir(), "session.db"), MaxFileSize: test.limit})
		if err != nil {
			t.Fatal(err)
		}
		media := &wpp.Media{Kind: wpp.MediaVideo, Size: test.size, Payload: []byte("x")}
		if _, err := e.Download(ctx, media); !errors.Is(err, wpp.ErrFileTooLarge) {
			t.Errorf("%s: got %v, want ErrFileTooLarge", name, err)
		}
	}
}
