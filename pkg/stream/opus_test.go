package stream

import (
	"bytes"
	"os/exec"
	"testing"

	"github.com/mccoyst/ogg"
)

// TestOpusPreambleSplitsHeadersAndAudio verifies that a comment page split
// across two Feed calls is held until complete, then returned with the
// following audio page as body.
func TestOpusPreambleSplitsHeadersAndAudio(t *testing.T) {
	id := makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............"))
	tags := makeOggPage(0, 0, 1, 1, []byte("OpusTags"))
	audio := makeOggPage(0, 960, 1, 2, []byte("audio-packet"))

	p := NewOpusPreamble()
	headers, body := p.Feed(concat(id, tags[:len(tags)/2]))
	if headers != nil || body != nil {
		t.Fatalf("partial comment page should wait, headers=%d body=%d", len(headers), len(body))
	}

	headers, body = p.Feed(concat(tags[len(tags)/2:], audio))
	if !bytes.Equal(headers, concat(id, tags)) {
		t.Fatalf("headers mismatch: got %d bytes, want %d", len(headers), len(id)+len(tags))
	}
	if !bytes.Equal(body, audio) {
		t.Fatalf("body mismatch: got %d bytes", len(body))
	}
}

// TestOpusPreambleStripsEmptyEOS verifies dedicated empty EOS pages are not
// forwarded on a continuous live stream.
func TestOpusPreambleStripsEmptyEOS(t *testing.T) {
	stream := concat(
		makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 1, 1, []byte("OpusTags")),
		makeOggPage(0, 960, 1, 2, []byte("audio")),
		makeOggPage(ogg.EOS, 1920, 1, 3, []byte("")),
	)

	p := NewOpusPreamble()
	headers, body := p.Feed(stream)
	if len(headers) == 0 {
		t.Fatal("expected headers")
	}
	if len(body) == 0 {
		t.Fatal("expected audio body")
	}
	pages := decodeAllPages(t, body)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	if pages[0].Type&ogg.EOS != 0 {
		t.Fatalf("audio page has EOS flag %#x", pages[0].Type)
	}
}

// TestOpusPreambleClearsEOSOnFinalAudio verifies the last audio page keeps its
// payload but loses the EOS flag FFmpeg sets at per-file encode end.
func TestOpusPreambleClearsEOSOnFinalAudio(t *testing.T) {
	stream := concat(
		makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 1, 1, []byte("OpusTags")),
		makeOggPage(ogg.EOS, 1920, 1, 2, []byte("audio")),
	)

	p := NewOpusPreamble()
	_, body := p.Feed(stream)
	pages := decodeAllPages(t, body)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	if pages[0].Type&ogg.EOS != 0 {
		t.Fatalf("final audio page still has EOS %#x", pages[0].Type)
	}
	if len(pages[0].Packet) == 0 || pages[0].Packet[0] != 'a' {
		t.Fatal("final audio payload was dropped")
	}
}

// TestOpusPreambleResetCollectsNewHeaders verifies that Reset drops the first
// bitstream so a later FFmpeg restart can collect a new OpusHead/OpusTags.
func TestOpusPreambleResetCollectsNewHeaders(t *testing.T) {
	first := concat(
		makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 1, 1, []byte("OpusTags")),
	)
	second := concat(
		makeOggPage(ogg.BOS, 0, 2, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 2, 1, []byte("OpusTags")),
		makeOggPage(0, 480, 2, 2, []byte("a")),
	)

	p := NewOpusPreamble()
	headers, body := p.Feed(first)
	if headers != nil || body != nil {
		t.Fatal("header pages alone should wait for the first audio page")
	}
	p.Reset()
	headers, body = p.Feed(second)
	if !bytes.HasPrefix(headers, []byte("OggS")) {
		t.Fatal("expected second-stream headers")
	}
	if len(body) == 0 {
		t.Fatal("expected audio after second headers")
	}
}

// TestSkipContinuedOggPages verifies that a late joiner does not receive a
// continued page that belongs to a packet that started earlier.
func TestSkipContinuedOggPages(t *testing.T) {
	cont := makeOggPage(ogg.COP, 1920, 1, 3, []byte("tail"))
	fresh := makeOggPage(0, 2880, 1, 4, []byte("fresh"))
	got := skipContinuedOggPages(concat(cont, fresh))
	if !bytes.Equal(got, fresh) {
		t.Fatalf("got %d bytes, want fresh page (%d)", len(got), len(fresh))
	}
}

// TestAlignOpusJoinHoldsPartialPage verifies that a truncated Ogg page is
// not emitted; the caller must wait for the rest of the capture.
func TestAlignOpusJoinHoldsPartialPage(t *testing.T) {
	fresh := makeOggPage(0, 2880, 1, 4, []byte("fresh"))
	out, ok := alignOpusJoin(fresh[:len(fresh)/2])
	if ok || out != nil {
		t.Fatal("partial page must wait for the rest of the page")
	}
	out, ok = alignOpusJoin(fresh)
	if !ok || !bytes.Equal(out, fresh) {
		t.Fatalf("complete page should be ready, ok=%v n=%d", ok, len(out))
	}
}

// TestOpusPreambleFromFFmpeg verifies that a real libopus Ogg stream yields
// OpusHead/OpusTags as headers and audio pages without a second identification.
func TestOpusPreambleFromFFmpeg(t *testing.T) {
	data := ffmpegOpus(t)
	p := NewOpusPreamble()
	headers, body := p.Feed(data)
	if len(headers) == 0 {
		t.Fatal("expected Ogg Opus headers from ffmpeg")
	}
	if !bytes.Contains(headers, []byte("OpusHead")) || !bytes.Contains(headers, []byte("OpusTags")) {
		t.Fatal("headers missing OpusHead or OpusTags")
	}
	if len(body) == 0 {
		t.Fatal("expected Opus audio pages")
	}
	if bytes.Contains(body, []byte("OpusHead")) {
		t.Fatal("audio body should not include identification header")
	}
	// Keep FFmpeg's Ogg pages intact. Rewriting OpusTags for encoder
	// stripping broke IcecastMetadataPlayer's ogg decoder.
}

// TestStripOpusEncoderTagsKeepsListenerFields verifies that encoder/vendor
// comments are removed while title, artist, and cover comments remain.
func TestStripOpusEncoderTagsKeepsListenerFields(t *testing.T) {
	packet := buildOpusTags("Lavf62.3.100", []string{
		"ENCODER=Lavc62.11.100 libopus",
		"TITLE=Afrikoj",
		"ARTIST=Linksmučiai",
		"METADATA_BLOCK_PICTURE=AAAA",
		"LANGUAGE=und",
	})
	headers := concat(
		makeOggPage(ogg.BOS, 0, 9, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 9, 1, packet),
	)
	got := stripOpusEncoderTags(headers)
	pages, ok := decodeOggPages(got)
	if !ok || len(pages) < 2 {
		t.Fatalf("rewritten headers: pages=%d ok=%v", len(pages), ok)
	}
	cleaned := pages[1].packet
	if !bytes.HasPrefix(cleaned, []byte("OpusTags")) {
		t.Fatal("missing OpusTags")
	}
	if bytes.Contains(cleaned, []byte("ENCODER")) || bytes.Contains(cleaned, []byte("Lavf")) || bytes.Contains(cleaned, []byte("LANGUAGE")) {
		t.Fatalf("encoder junk still present: %q", cleaned)
	}
	if !bytes.Contains(cleaned, []byte("TITLE=Afrikoj")) || !bytes.Contains(cleaned, []byte("ARTIST=Linksmučiai")) {
		t.Fatal("listener tags were dropped")
	}
	if !bytes.Contains(cleaned, []byte("METADATA_BLOCK_PICTURE=AAAA")) {
		t.Fatal("cover comment was dropped")
	}
}

// TestStampOpusPositionKeepsVendorAndTitle verifies POSITION is added
// without clearing FFmpeg's vendor string or listener tags.
func TestStampOpusPositionKeepsVendorAndTitle(t *testing.T) {
	packet := buildOpusTags("Lavf62.3.100", []string{"TITLE=Afrikoj"})
	headers := concat(
		makeOggPage(ogg.BOS, 0, 9, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 9, 1, packet),
	)
	got := stampOpusPosition(headers, 125000)
	pages, ok := decodeOggPages(got)
	if !ok || len(pages) < 2 {
		t.Fatal("stamped headers")
	}
	tags := pages[1].packet
	if !bytes.Contains(tags, []byte("Lavf62.3.100")) {
		t.Fatal("vendor was rewritten")
	}
	if !bytes.Contains(tags, []byte("TITLE=Afrikoj")) {
		t.Fatal("title dropped")
	}
	if !bytes.Contains(tags, []byte("POSITION=125000")) {
		t.Fatal("missing POSITION")
	}
}

// TestStampOpusTagsWritesPlayableDuration writes DURATION as the audible
// window after leading and trailing silence, not the file length.
func TestStampOpusTagsWritesPlayableDuration(t *testing.T) {
	packet := buildOpusTags("Lavf62.3.100", []string{"TITLE=Afrikoj", "duration=180.000000"})
	headers := concat(
		makeOggPage(ogg.BOS, 0, 9, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 9, 1, packet),
	)
	got := StampOpusTags(headers, 125000, 48000)
	pages, ok := decodeOggPages(got)
	if !ok || len(pages) < 2 {
		t.Fatal("stamped headers")
	}
	tags := pages[1].packet
	if !bytes.Contains(tags, []byte("DURATION=48000")) {
		t.Fatalf("missing DURATION: %q", tags)
	}
	if !bytes.Contains(tags, []byte("POSITION=125000")) {
		t.Fatal("missing POSITION")
	}
	if !bytes.Contains(tags, []byte("TITLE=Afrikoj")) {
		t.Fatal("title dropped")
	}
}

// TestOpusPreambleSongBoundaryReturnsHeaders verifies a second logical
// bitstream after headerDone yields fresh OpusHead/OpusTags for in-band
// delivery to connected listeners (no EOS between songs).
func TestOpusPreambleSongBoundaryReturnsHeaders(t *testing.T) {
	firstSong := concat(
		makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 1, 1, []byte("OpusTags")),
		makeOggPage(0, 960, 1, 2, []byte("audio1")),
		makeOggPage(ogg.EOS, 1920, 1, 3, []byte("tail")),
	)
	secondSong := concat(
		makeOggPage(ogg.BOS, 0, 2, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 2, 1, []byte("OpusTags2")),
		makeOggPage(0, 1440, 2, 2, []byte("audio2")),
	)

	p := NewOpusPreamble()
	firstHeaders, firstBody := p.Feed(firstSong)
	if len(firstBody) == 0 {
		t.Fatal("expected first song audio")
	}

	boundaryHeaders, secondBody := p.Feed(secondSong)
	if len(boundaryHeaders) == 0 {
		t.Fatal("expected headers at song boundary")
	}
	if !bytes.Contains(boundaryHeaders, []byte("OpusHead")) || !bytes.Contains(boundaryHeaders, []byte("OpusTags2")) {
		t.Fatal("boundary headers missing identification or comment pages")
	}
	if len(secondBody) == 0 {
		t.Fatal("expected second song audio")
	}

	if len(firstHeaders) == 0 {
		t.Fatal("expected first song headers")
	}
}

// TestOpusPreambleFeedStillDecodes verifies that concatenated Feed output
// is still a valid Ogg Opus bitstream for FFmpeg.
func TestOpusPreambleFeedStillDecodes(t *testing.T) {
	data := ffmpegOpus(t)
	p := NewOpusPreamble()
	headers, body := p.Feed(data)
	cmd := exec.Command("ffmpeg", "-hide_banner", "-nostdin", "-i", "pipe:0", "-f", "null", "-")
	cmd.Stdin = bytes.NewReader(concat(headers, body))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg decode listen bytes: %v\n%s", err, out)
	}
}

// buildOpusTags serializes a vendor string and comment list as an OpusTags packet.
func buildOpusTags(vendor string, comments []string) []byte {
	out := []byte("OpusTags")
	out = appendU32(out, uint32(len(vendor)))
	out = append(out, vendor...)
	out = appendU32(out, uint32(len(comments)))
	for _, c := range comments {
		out = appendU32(out, uint32(len(c)))
		out = append(out, c...)
	}
	return out
}

// appendU32 appends v as little-endian uint32 for Vorbis comment lengths.
func appendU32(b []byte, v uint32) []byte {
	return append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
}

// ffmpegOpus encodes a short sine wave as Ogg Opus via FFmpeg, skipping
// when the binary is not installed.
func ffmpegOpus(t *testing.T) []byte {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	cmd := exec.Command("ffmpeg", "-hide_banner", "-nostdin", "-f", "lavfi",
		"-i", "sine=frequency=440:duration=0.5",
		"-c:a", "libopus", "-b:a", "64k", "-ar", "48000", "-f", "opus", "-")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffmpeg opus: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("ffmpeg opus wrote nothing")
	}
	return out
}

// makeOggPage wraps encodeOggPacket so tests can build synthetic streams.
func makeOggPage(headerType byte, granule uint64, serial, seq uint32, packet []byte) []byte {
	return encodeOggPacket(headerType, granule, serial, seq, packet)
}

// concat concatenates byte slices for building multi-page test payloads.
func concat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}
