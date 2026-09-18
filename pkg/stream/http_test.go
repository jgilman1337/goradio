package stream

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/mccoyst/ogg"
)

// mpegFrame is a minimal MPEG-1 Layer III header so live-intro tests
// satisfy hasFramedAudioLocked.
var mpegFrame = []byte{0xff, 0xfb, 0x90, 0x64, 0x00, 0x00, 0x00, 0x00}

// errRead is a sentinel from a background listener that captured bytes
// instead of a transport error.
type errRead struct {
	// n is the number of bytes read from the live body.
	n int
	// b is those bytes, copied so the request buffer can be reused.
	b []byte
}

// Error implements error so the goroutine can send either a real failure
// or the captured prefix on one channel.
func (e errRead) Error() string { return string(e.b) }

// TestHTTPStreamSendsOpusPreambleFirst verifies a new Opus client receives
// SetPreamble before any later Publish payload.
func TestHTTPStreamSendsOpusPreambleFirst(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()
	s.SetPreamble([]byte("HEAD"))
	s.Publish([]byte("!"))

	body := readStreamPrefix(t, s, 5)
	if string(body) != "HEAD!" {
		t.Fatalf("prefix = %q, want HEAD!", body)
	}
}

// TestHTTPStreamStampsID3PositionForLateJoiner verifies a late MP3 client
// gets POSITION from the playhead plus the current burst frame.
func TestHTTPStreamStampsID3PositionForLateJoiner(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatMP3})
	defer s.Close()
	song := &ffmpeg.Metadata{Title: "O, Meile", Artist: "Linksmučiai", Duration: time.Minute}
	s.SetListenSong(song)
	s.SetPreamble(EncodeID3v2(song, 0))
	s.SetPlayheadMS(45000)
	s.Publish(mpegFrame)

	s.mu.Lock()
	intro, _, _ := s.snapshotIntroLocked()
	s.mu.Unlock()
	if !bytes.Contains(intro, []byte("POSITION")) || !bytes.Contains(intro, []byte("45000")) {
		t.Fatalf("late-join ID3 missing POSITION: %q", intro)
	}
	if !bytes.Contains(intro, mpegFrame) {
		t.Fatal("late-join intro omitted current MP3 burst")
	}
}

// TestHTTPStreamLiveID3OmitsDurationForMP3 keeps TLEN/DURATION off the
// Icecast intro so HTML5 does not treat the live body as a finite file.
func TestHTTPStreamLiveID3OmitsDurationForMP3(t *testing.T) {
	song := &ffmpeg.Metadata{
		Title:    "O, Meile",
		Duration: 180 * time.Second,
		Silence: &ffmpeg.Silence{
			SilenceStart: 2 * time.Second,
			SilenceEnd:   50 * time.Second,
		},
	}
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatMP3})
	s.SetListenSong(song)
	s.SetPreamble(EncodeID3v2Live(song, 0))
	s.SetPlayheadMS(1000)
	s.Publish(mpegFrame)
	s.mu.Lock()
	intro, _, _ := s.snapshotIntroLocked()
	s.mu.Unlock()
	s.Close()
	if bytes.Contains(intro, []byte("TLEN")) || bytes.Contains(intro, []byte("DURATION")) {
		t.Fatalf("live MP3 intro must omit duration frames: %q", intro)
	}
	if !bytes.Contains(intro, []byte("O, Meile")) {
		t.Fatal("live MP3 intro missing title")
	}
}

// TestHTTPStreamMP3HoldsBodyUntilAudioFrames avoids sending ID3-only intros
// that browsers treat as a finished file when the encoder is still opening.
func TestHTTPStreamMP3HoldsBodyUntilAudioFrames(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatMP3})
	defer s.Close()
	song := &ffmpeg.Metadata{Title: "O, Meile", Duration: time.Minute}
	s.SetListenSong(song)
	s.SetPreamble(EncodeID3v2(song, 0))
	s.mu.Lock()
	intro, _, _ := s.snapshotIntroLocked()
	s.mu.Unlock()
	if len(intro) != 0 {
		t.Fatalf("ID3-only intro = %d bytes, want hold until Publish", len(intro))
	}
}

// TestHTTPStreamClearBurstDropsStaleMP3Intro verifies PauseAfter encoder
// stop cannot leave a leftover chunk for the next /listen.
func TestHTTPStreamClearBurstDropsStaleMP3Intro(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatMP3})
	defer s.Close()
	frames := []byte{0xff, 0xfb, 0x90, 0x64, 0x00, 0x00, 0x00, 0x00}
	s.Publish(frames)
	s.ClearBurst()
	s.mu.Lock()
	intro, _, _ := s.snapshotIntroLocked()
	s.mu.Unlock()
	if len(intro) != 0 {
		t.Fatalf("cleared intro = %d bytes, want hold until the next Publish", len(intro))
	}
}

// TestHTTPStreamClearBurstDropsStaleAACAndOpusIntros is the same leftover-file
// hazard for the other live codecs.
func TestHTTPStreamClearBurstDropsStaleAACAndOpusIntros(t *testing.T) {
	adts := []byte{0xff, 0xf1, 0x50, 0x80, 0x01, 0xff, 0xfc, 0x00}
	t.Run("aac", func(t *testing.T) {
		s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatAAC})
		defer s.Close()
		s.Publish(adts)
		s.ClearBurst()
		s.mu.Lock()
		intro, _, _ := s.snapshotIntroLocked()
		s.mu.Unlock()
		if len(intro) != 0 {
			t.Fatalf("aac intro = %d bytes after ClearBurst", len(intro))
		}
	})
	t.Run("opus", func(t *testing.T) {
		s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
		defer s.Close()
		s.SetPreamble([]byte("HEAD"))
		s.Publish([]byte("page"))
		s.ClearBurst()
		s.mu.Lock()
		intro, _, _ := s.snapshotIntroLocked()
		s.mu.Unlock()
		if len(intro) != 0 {
			t.Fatalf("opus intro = %d bytes after ClearBurst", len(intro))
		}
	})
}

// TestHTTPStreamOverflowKeepsClient drops unplayed catch-up instead of
// closing the HTTP body, which HTML5 would treat as ended.
func TestHTTPStreamOverflowKeepsClient(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatMP3})
	defer s.Close()
	client := NewQueue(1, Callbacks[[]byte]{
		OnEnqueue: func(audio []byte) []byte { return append([]byte(nil), audio...) },
	})
	s.clients.Set("slow", client)
	s.Publish(mpegFrame)
	s.Publish(append(append([]byte(nil), mpegFrame...), 0x01))
	if _, ok := s.clients.Get("slow"); !ok {
		t.Fatal("overflow disconnected the listener")
	}
}

// TestHTTPStreamMP3PublishDropsFFmpegID3 keeps muxer tags out of the live body.
func TestHTTPStreamMP3PublishDropsFFmpegID3(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatMP3})
	defer s.Close()
	tag := []byte("ID3\x04\x00\x00\x00\x00\x00\x00")
	frames := []byte{0xff, 0xfb, 0x90, 0x64, 0x00, 0x00, 0x00, 0x00}
	s.Publish(tag)
	s.mu.Lock()
	intro, _, _ := s.snapshotIntroLocked()
	s.mu.Unlock()
	if len(intro) != 0 {
		t.Fatalf("ID3 publish became intro (%d bytes)", len(intro))
	}
	s.Publish(frames)
	s.mu.Lock()
	intro, _, _ = s.snapshotIntroLocked()
	s.mu.Unlock()
	if !bytes.HasPrefix(intro, frames) && !bytes.Contains(intro, frames) {
		t.Fatalf("intro missing MPEG frames: %q", intro)
	}
	if bytes.Contains(intro, []byte("ID3\x04")) {
		t.Fatalf("intro still has muxer ID3: %q", intro[:min(16, len(intro))])
	}
}

// TestHTTPStreamAACLateJoinOmitsID3 verifies AAC intros start on ADTS, not
// an ID3 tag. IcecastMetadataPlayer rejects audio/aac that begins with ID3.
func TestHTTPStreamAACLateJoinOmitsID3(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatAAC})
	defer s.Close()
	song := &ffmpeg.Metadata{Title: "O, Meile", Duration: time.Minute}
	s.SetListenSong(song)
	s.SetPlayheadMS(1000)
	s.Publish([]byte{0xff, 0xf1, 0x50, 0x80, 0x01, 0xff, 0xfc, 0x00})

	s.mu.Lock()
	intro, _, _ := s.snapshotIntroLocked()
	s.mu.Unlock()
	if bytes.Contains(intro, []byte("ID3")) {
		t.Fatalf("AAC intro included ID3: %q", intro[:min(32, len(intro))])
	}
	if len(intro) < 2 || intro[0] != 0xff || intro[1]&0xf6 != 0xf0 {
		t.Fatalf("AAC intro missing ADTS sync: %x", intro[:min(8, len(intro))])
	}
}

// TestHTTPStreamStampsOpusPositionForLateJoiner verifies Opus comment
// headers for a new client include POSITION from the playhead.
func TestHTTPStreamStampsOpusPositionForLateJoiner(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()
	packet := buildOpusTags("Lavf62.3.100", []string{"TITLE=Afrikoj"})
	headers := concat(
		makeOggPage(ogg.BOS, 0, 9, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 9, 1, packet),
	)
	s.SetPreamble(headers)
	s.SetListenSong(&ffmpeg.Metadata{
		Title:    "Afrikoj",
		Duration: 180 * time.Second,
		Silence: &ffmpeg.Silence{
			SilenceStart: 2 * time.Second,
			SilenceEnd:   50 * time.Second,
		},
	})
	s.SetPlayheadMS(125000)
	s.Publish(makeOggPage(0, 960, 9, 2, []byte("audio")))

	s.mu.Lock()
	intro, _, _ := s.snapshotIntroLocked()
	s.mu.Unlock()
	if !bytes.Contains(intro, []byte("POSITION=125000")) {
		t.Fatalf("late-join OpusTags missing POSITION: %q", intro)
	}
	if bytes.Contains(intro, []byte("DURATION=")) {
		t.Fatalf("live Opus intro must omit DURATION: %q", intro)
	}
}

// TestHTTPStreamBurstsRecentOpusAfterPreamble verifies only the last Opus
// publish is replayed after headers so a late joiner can start without a
// multi-second backlog.
func TestHTTPStreamBurstsRecentOpusAfterPreamble(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()
	s.SetPreamble([]byte("HEAD"))
	s.Publish([]byte("one"))
	s.Publish([]byte("two"))
	s.Publish([]byte("three"))
	s.Publish([]byte("four"))

	body := readStreamPrefix(t, s, len("HEADfour"))
	if string(body) != "HEADfour" {
		t.Fatalf("prefix = %q, want HEAD plus the last publish", body)
	}
}

// TestHTTPStreamOpusStartsOnFreshPageAcrossChunks verifies continued pages
// and a split page are held until a complete fresh audio page is available.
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

	want := rebaseOpusGranules(concat(head, fresh), &opusJoinClock{})
	body := readStreamPrefix(t, s, len(want))
	if string(body) != string(want) {
		t.Fatalf("late join got %d bytes, want preamble plus a granule-zero audio page", len(body))
	}
}

// TestHTTPStreamBurstsLatestMP3Chunk verifies an MP3 late joiner receives
// only the most recent Publish, not earlier frames.
func TestHTTPStreamBurstsLatestMP3Chunk(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatMP3})
	defer s.Close()
	s.Publish(append([]byte(nil), mpegFrame...))
	s.Publish(append([]byte{0xff, 0xfb}, mpegFrame[2:]...))

	body := readStreamPrefix(t, s, 8)
	if !bytes.HasPrefix(body, []byte{0xff, 0xfb}) {
		t.Fatalf("prefix = %q, want MPEG sync", body)
	}
}

// TestHTTPStreamWithoutFormatDoesNotReplay verifies that with no Format,
// a late joiner waits for the next live Publish instead of a stored burst.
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

// TestHTTPStreamSetPreambleDoesNotPushToExistingClients verifies SetPreamble
// only updates late-join headers and does not inject them into live bodies.
func TestHTTPStreamSetPreambleDoesNotPushToExistingClients(t *testing.T) {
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
		n, _ := io.ReadAtLeast(resp.Body, buf, 4)
		got <- append([]byte(nil), buf[:n]...)
	}()

	time.Sleep(50 * time.Millisecond)
	s.Publish([]byte("LIVE"))
	s.SetPreamble([]byte("HEADERS!"))

	select {
	case body := <-got:
		if string(body) != "LIVE" {
			t.Fatalf("got %q, want LIVE only", body)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out")
	}
}

// TestHTTPStreamClientCountTracksOpenBodies verifies ClientCount follows
// connect and cancel of a /listen request.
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

// TestHTTPStreamFlushesHeadersBeforeFirstPublish verifies /listen returns
// 200 while FFmpeg has not yet published a chunk.
func TestHTTPStreamFlushesHeadersBeforeFirstPublish(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatMP3})
	defer s.Close()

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
		req.Header.Set("Icy-MetaData", "1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			errCh <- err
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			errCh <- errRead{n: resp.StatusCode, b: []byte("status")}
			return
		}
		if resp.Header.Get("Icy-Metaint") == "" {
			errCh <- errRead{n: 0, b: []byte("missing Icy-Metaint")}
			return
		}
		errCh <- nil
		_, _ = io.Copy(io.Discard, resp.Body)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("headers not flushed before first Publish")
	}
	cancel()
}

// TestClientSocketIDUsesRemoteAddress verifies listener identity follows the
// peer TCP address rather than a random request ID.
func TestClientSocketIDUsesRemoteAddress(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "http://example.test/stream", nil)
	request.RemoteAddr = "127.0.0.1:42001"

	if got := clientSocketID(request); !strings.HasPrefix(got, request.RemoteAddr+"+") {
		t.Fatalf("client socket ID = %q, want prefix %q", got, request.RemoteAddr+"+")
	}
}

// TestHTTPStreamDisconnectListenersEndsBody verifies DisconnectListeners
// closes the HTTP body after queued audio is drained.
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

// TestHTTPStreamOpusInBandICYWhenRequested verifies ICY clients receive
// in-band metadata on Opus /listen bodies while plain audio clients stay on
// clean Ogg (see TestHTTPStreamOpusSkipsInBandICYWithoutRequest).
func TestHTTPStreamOpusInBandICYWhenRequested(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()

	head := makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............"))
	audio := makeOggPage(0, 2880, 1, 4, bytes.Repeat([]byte("a"), 20000))
	s.SetPreamble(head)
	s.SetICY(FormatICYStreamTitle("Artist", "Title"))
	s.Publish(audio)

	body := readStreamPrefixWithHeaders(t, s, len(head)+len(audio), map[string]string{
		"Icy-MetaData": "1",
	})
	if !bytes.Contains(body, []byte("StreamTitle")) {
		t.Fatalf("Opus body missing in-band ICY metadata for Icy-MetaData client")
	}
	if !bytes.Contains(body, []byte("OggS")) {
		t.Fatalf("Opus body missing Ogg capture pattern")
	}
}

// TestHTTPStreamOpusSkipsInBandICYWithoutRequest verifies html5 audio
// connections that omit Icy-MetaData receive valid Ogg without ICY blocks.
func TestHTTPStreamOpusSkipsInBandICYWithoutRequest(t *testing.T) {
	s := NewHTTPStream(HTTPConfig{BitrateKbps: 128, Format: atypes.FormatOPUS})
	defer s.Close()

	head := makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............"))
	audio := makeOggPage(0, 2880, 1, 4, bytes.Repeat([]byte("a"), 20000))
	s.SetPreamble(head)
	s.SetICY(FormatICYStreamTitle("Artist", "Title"))
	s.Publish(audio)

	body := readStreamPrefix(t, s, len(head)+len(audio))
	if bytes.Contains(body, []byte("StreamTitle")) {
		t.Fatalf("Opus body contained in-band ICY metadata without Icy-MetaData request")
	}
	if !bytes.Contains(body, []byte("OggS")) {
		t.Fatalf("Opus body missing Ogg capture pattern")
	}
}

// readStreamPrefixWithHeaders starts a test server, reads n bytes from
// /listen with optional request headers, then cancels so ServeHTTP can exit.
func readStreamPrefixWithHeaders(t *testing.T, handler http.Handler, n int, headers map[string]string) []byte {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(handler)
	defer srv.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if headers["Icy-MetaData"] == "1" && resp.Header.Get("Icy-Metaint") == "" {
		t.Fatalf("Icy-Metaint missing for Icy-MetaData client")
	}

	buf := make([]byte, n)
	if _, err := io.ReadAtLeast(resp.Body, buf, n); err != nil {
		t.Fatal(err)
	}
	return buf
}

// readStreamPrefix starts a test server, reads n bytes from /listen, then
// cancels so ServeHTTP can exit.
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

// containsPrefix reports whether b starts with s without allocating a
// second slice.
func containsPrefix(b []byte, s string) bool {
	return len(b) >= len(s) && string(b[:len(s)]) == s
}
