package stream

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/mccoyst/ogg"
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

func TestHTTPStreamBurstsRecentOpusAfterPreamble(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()
	s.SetPreamble([]byte("HEAD"))
	s.Publish([]byte("one"))
	s.Publish([]byte("two"))
	s.Publish([]byte("three"))
	s.Publish([]byte("four"))

	body := readStreamPrefix(t, s, 16)
	if string(body) != "HEADtwothreefour" {
		t.Fatalf("prefix = %q, want HEAD plus the last three publishes", body)
	}
}

func TestHTTPStreamOpusStartsOnFreshPageAcrossChunks(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()

	head := makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............"))
	cont := makeOggPage(ogg.COP, 1920, 1, 3, []byte("tail"))
	fresh := makeOggPage(0, 2880, 1, 4, []byte("fresh-audio"))
	s.SetPreamble(head)
	s.Publish(cont)
	s.Publish(fresh[:len(fresh)/2])
	s.Publish(fresh[len(fresh)/2:])

	want := concat(head, fresh)
	body := readStreamPrefix(t, s, len(want))
	if string(body) != string(want) {
		t.Fatalf("late join got %d bytes, want preamble plus the first complete audio page", len(body))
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

func TestHTTPStreamClientCountTracksOpenBodies(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()
	if s.ClientCount() != 0 {
		t.Fatalf("ClientCount = %d, want 0", s.ClientCount())
	}

	srv := httptest.NewServer(s)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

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
		_, err = io.Copy(io.Discard, resp.Body)
		errCh <- err
	}()

	deadline := time.Now().Add(2 * time.Second)
	for s.ClientCount() != 1 {
		if time.Now().After(deadline) {
			t.Fatal("ClientCount did not become 1")
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	select {
	case <-errCh:
	case <-time.After(2 * time.Second):
		t.Fatal("listen body did not end")
	}

	deadline = time.Now().Add(2 * time.Second)
	for s.ClientCount() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("ClientCount = %d, want 0 after close", s.ClientCount())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHTTPStreamDisconnectListenersEndsBody(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()

	srv := httptest.NewServer(s)
	defer srv.Close()

	done := make(chan error, 1)
	go func() {
		resp, err := http.Get(srv.URL)
		if err != nil {
			done <- err
			return
		}
		defer resp.Body.Close()
		_, err = io.Copy(io.Discard, resp.Body)
		done <- err
	}()

	time.Sleep(50 * time.Millisecond)
	s.Publish([]byte("TAIL"))
	s.DisconnectListeners()

	select {
	case err := <-done:
		if err != nil && err != io.EOF {
			t.Fatalf("body: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("listen body did not end after DisconnectListeners")
	}
}

func TestHTTPStreamInsertsICYWhenRequested(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, IcyMetaInt: 8})
	defer s.Close()
	s.SetICY(FormatICYStreamTitle("", "O, Meile"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(s)
	defer srv.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Icy-MetaData", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Icy-Metaint") != "8" {
		t.Fatalf("Icy-Metaint = %q, want 8", resp.Header.Get("Icy-Metaint"))
	}

	s.Publish([]byte("12345678ABCD"))
	block := encodeICYBlock(FormatICYStreamTitle("", "O, Meile"))
	need := 8 + len(block) + 4
	buf := make([]byte, need)
	if _, err := io.ReadAtLeast(resp.Body, buf, need); err != nil {
		t.Fatal(err)
	}
	if string(buf[:8]) != "12345678" {
		t.Fatalf("audio prefix = %q", buf[:8])
	}
	if !bytes.Equal(buf[8:8+len(block)], block) {
		t.Fatalf("icy block = %q, want %q", buf[8:8+len(block)], block)
	}
}

func TestHTTPStreamSkipsICYWithoutRequest(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, IcyMetaInt: 8})
	defer s.Close()
	s.SetICY(FormatICYStreamTitle("", "O, Meile"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(s)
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
	if resp.Header.Get("Icy-Metaint") != "" {
		t.Fatal("Icy-Metaint should be omitted when Icy-MetaData is not requested")
	}

	s.Publish([]byte("12345678"))
	buf := make([]byte, 8)
	if _, err := io.ReadAtLeast(resp.Body, buf, 8); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "12345678" {
		t.Fatalf("body = %q, want raw audio", buf)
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
