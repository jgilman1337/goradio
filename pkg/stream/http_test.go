package stream

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
)

func TestHTTPStreamSendsOpusPreambleFirst(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()
	s.SetPreamble([]byte("HEAD"))

	body := readStreamPrefix(t, s, 4)
	if string(body) != "HEAD" {
		t.Fatalf("prefix = %q, want HEAD", body)
	}
}

func TestHTTPStreamBurstsLatestMP3Chunk(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatMP3})
	defer s.Close()
	s.Publish([]byte("old"))
	s.Publish([]byte("FRAME"))

	body := readStreamPrefix(t, s, 5)
	if string(body) != "FRAME" {
		t.Fatalf("prefix = %q, want FRAME", body)
	}
}

func TestHTTPStreamWithoutFormatDoesNotReplay(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128})
	defer s.Close()
	s.Publish([]byte("OLD"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(s)
	defer srv.Close()

	errCh := make(chan error, 1)
	go func() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		if err != nil {
			errCh <- err
			return
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			errCh <- err
			return
		}
		defer resp.Body.Close()
		buf := make([]byte, 3)
		n, err := resp.Body.Read(buf)
		if n > 0 {
			errCh <- errRead{n: n, b: append([]byte(nil), buf[:n]...)}
			return
		}
		errCh <- err
	}()

	select {
	case err := <-errCh:
		t.Fatalf("late joiner received data without a format burst: %v", err)
	case <-time.After(150 * time.Millisecond):
	}

	s.Publish([]byte("NEW"))
	select {
	case err := <-errCh:
		got, ok := err.(errRead)
		if !ok {
			t.Fatalf("read: %v", err)
		}
		if string(got.b) != "NEW" {
			t.Fatalf("got %q, want NEW", got.b)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for live audio")
	}
}

func TestHTTPStreamInjectsPreambleIntoExistingClients(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(s)
	defer srv.Close()

	got := make(chan []byte, 1)
	go func() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		if err != nil {
			return
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		buf := make([]byte, 16)
		n, _ := io.ReadAtLeast(resp.Body, buf, 8)
		got <- append([]byte(nil), buf[:n]...)
	}()

	time.Sleep(50 * time.Millisecond)
	s.Publish([]byte("LIVE"))
	s.SetPreamble([]byte("HEADERS!"))

	select {
	case body := <-got:
		if string(body[:8]) != "LIVEHEAD" && string(body[:8]) != "HEADERS!" {
			// LIVE then injected HEADERS!
			if !containsPrefix(body, "LIVE") || !containsPrefix(body[4:], "HEAD") {
				t.Fatalf("got %q, want LIVE then HEADERS!", body)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out")
	}
}

func readStreamPrefix(t *testing.T, handler http.Handler, n int) []byte {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(handler)
	defer srv.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	buf := make([]byte, n)
	if _, err := io.ReadAtLeast(resp.Body, buf, n); err != nil {
		t.Fatal(err)
	}
	return buf
}

type errRead struct {
	n int
	b []byte
}

func (e errRead) Error() string { return string(e.b) }

func containsPrefix(b []byte, s string) bool {
	return len(b) >= len(s) && string(b[:len(s)]) == s
}
