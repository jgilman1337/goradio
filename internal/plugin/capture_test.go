package plugin

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRewriteStdoutOutputReplacesDashO turns the stdout template into a file path.
func TestRewriteStdoutOutputReplacesDashO(t *testing.T) {
	got, err := rewriteStdoutOutput([]string{"yt-dlp", "--sponsorblock-remove", "sponsor", "-o", "-", "https://example"}, "/tmp/audio.%(ext)s")
	if err != nil {
		t.Fatal(err)
	}
	if got[4] != "/tmp/audio.%(ext)s" {
		t.Fatalf("output = %q", got[4])
	}
	if _, err := rewriteStdoutOutput([]string{"yt-dlp", "-o", "file"}, "/tmp/audio.%(ext)s"); err == nil {
		t.Fatal("expected a missing stdout output to fail")
	}
}

// TestFindDownloadedMediaSkipsPartialFiles keeps the finished download and ignores leftovers.
func TestFindDownloadedMediaSkipsPartialFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "audio.m4a.part"), []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "audio.uncut.m4a"), []byte("uncut"), 0o600); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, "audio.m4a")
	if err := os.WriteFile(kept, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := findDownloadedMedia(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != kept {
		t.Fatalf("media = %q", got)
	}
}

// TestSponsorblockRemoveEncodesFinishedFile runs the file path with a stand-in for yt-dlp.
func TestSponsorblockRemoveEncodesFinishedFile(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-ytdlp.sh")
	body := `#!/bin/sh
out=""
prev=""
for arg in "$@"; do
	if [ "$prev" = "-o" ]; then
		out="$arg"
	fi
	prev="$arg"
done
out=$(printf '%s' "$out" | sed 's/%(ext)s/wav/')
exec ffmpeg -hide_banner -loglevel error -f lavfi -i anullsrc=r=8000:cl=stereo -t 1 -y "$out"
`
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	wav := filepath.Join(dir, "capture.wav")
	capture, err := startCapture([]string{script, "--sponsorblock-remove", "sponsor,intro", "-o", "-", "https://example"}, "", 8000, wav)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && !capture.done() {
		time.Sleep(50 * time.Millisecond)
	}
	if !capture.done() {
		capture.kill()
		t.Fatal("file capture did not finish")
	}
	if capture.failed() {
		t.Fatal("file capture failed")
	}
	info, err := os.Stat(wav)
	if err != nil || info.Size() == 0 {
		t.Fatalf("wav: %v", err)
	}
	duration, err := probeAudioDuration(wav)
	if err != nil {
		t.Fatal(err)
	}
	if duration < 500*time.Millisecond || duration > 2*time.Second {
		t.Fatalf("duration = %s", duration)
	}
}
