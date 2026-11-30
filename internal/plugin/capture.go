package plugin

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// runningCapture is one download being written to a normal audio file.
// The station encoder opens that file with the usual FFmpeg transcode.
type runningCapture struct {
	// path is the finished audio file.
	path string
	// id is the plugin media id, used to unblock a failed download.
	id string
	// song is the queue metadata that plays this file.
	song *ffmpeg.Metadata
	// dropped is set when a capture is failed so inflight is decremented once.
	dropped atomic.Bool
	// src is the plugin command, usually yt-dlp.
	src *exec.Cmd
	// encoder writes the WAV file. A piped capture starts it with src.
	// A SponsorBlock capture starts it after yt-dlp finishes the file.
	encoder *exec.Cmd
	// downloadDir is set when yt-dlp must write a file so --sponsorblock-remove can run.
	downloadDir string
	// sampleRate is the WAV sample rate used after a file download.
	sampleRate int
	// srcLog collects yt-dlp output for a file download.
	srcLog *bytes.Buffer
	// finished is set after both processes have exited.
	finished atomic.Bool
	// ready is set once the WAV file is complete and playable.
	ready atomic.Bool
	// mu protects encodeErr and retired.
	mu sync.Mutex
	// encodeErr is set when the download or the WAV encode fails.
	encodeErr error
	// retired is set when the song leaves the playhead.
	retired bool
	// remove deletes the audio file. Tests replace it.
	remove func(string) error
}

// startCapture writes a WAV file to path.
// --sponsorblock-remove downloads to a file first, because yt-dlp skips that
// post-process when the output is stdout. Other captures pipe stdout into FFmpeg.
func startCapture(argv []string, filter string, sampleRate int, path string) (*runningCapture, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("plugin: capture argv is empty")
	}
	if sampleRate <= 0 {
		return nil, fmt.Errorf("plugin: capture sample rate is required")
	}
	// SponsorBlock removal needs a finished file, so this path does not use the pipe.
	if captureRemovesSponsors(argv) {
		return startFileCapture(argv, sampleRate, path)
	}

	src := exec.Command(argv[0], argv[1:]...)
	srcOut, err := src.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("plugin: capture stdout: %w", err)
	}
	srcErr, err := src.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("plugin: capture stderr: %w", err)
	}

	args := []string{
		"-hide_banner", "-nostdin", "-loglevel", "error",
		"-i", "pipe:0",
		"-vn",
		"-ac", "2",
		"-ar", fmt.Sprintf("%d", sampleRate),
	}
	// An empty filter leaves the downloaded audio intact.
	if filter != "" {
		args = append(args, "-af", filter)
	}
	// WAV is a normal input for the station transcode. Playback does not
	// use a second raw-PCM encoder.
	args = append(args, "-f", "wav", "-y", path)
	encoder := exec.Command(ffmpegPath(), args...)
	encoder.Stdin = srcOut
	encErr, err := encoder.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("plugin: encoder stderr: %w", err)
	}

	if err := src.Start(); err != nil {
		return nil, fmt.Errorf("plugin: start capture: %w", err)
	}
	if err := encoder.Start(); err != nil {
		_ = src.Process.Kill()
		_ = src.Wait()
		return nil, fmt.Errorf("plugin: start encoder: %w", err)
	}
	// Discard both logs. A full pipe would stall yt-dlp or FFmpeg.
	go io.Copy(io.Discard, srcErr)
	go io.Copy(io.Discard, encErr)

	capture := &runningCapture{
		path:    path,
		src:     src,
		encoder: encoder,
		remove:  os.Remove,
	}
	go capture.wait()
	return capture, nil
}

// wait records completion after the decoder and the source both exit.
func (c *runningCapture) wait() {
	// A file download finishes yt-dlp before FFmpeg reads the cut audio.
	if c.downloadDir != "" {
		c.waitDownloadedFile()
		return
	}
	// Closing the source stdout unblocks FFmpeg, so wait for the source first.
	srcErr := c.src.Wait()
	encErr := c.encoder.Wait()
	c.mu.Lock()
	if encErr != nil {
		c.encodeErr = encErr
	} else if srcErr != nil {
		c.encodeErr = srcErr
	}
	c.mu.Unlock()
	c.finished.Store(true)
}

// done reports whether the WAV writer has exited.
func (c *runningCapture) done() bool {
	return c.finished.Load()
}

// failed reports whether the download or WAV encode exited with an error.
func (c *runningCapture) failed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.encodeErr != nil
}

// kill stops a capture that is no longer needed.
func (c *runningCapture) kill() {
	c.mu.Lock()
	src := c.src
	encoder := c.encoder
	c.mu.Unlock()
	if src != nil && src.Process != nil {
		_ = src.Process.Kill()
	}
	if encoder != nil && encoder.Process != nil {
		_ = encoder.Process.Kill()
	}
}

// retire deletes the audio file after the song leaves the playhead.
func (c *runningCapture) retire() {
	c.mu.Lock()
	c.retired = true
	c.mu.Unlock()
	c.kill()
	c.removeFile()
}

// removeFile deletes the audio file once and any leftover download directory.
func (c *runningCapture) removeFile() {
	c.removeDownloadDir()
	if c.path == "" || c.remove == nil {
		return
	}
	_ = c.remove(c.path)
	c.path = ""
}

// removeDownloadDir deletes the yt-dlp output directory once.
func (c *runningCapture) removeDownloadDir() {
	if c.downloadDir == "" {
		return
	}
	_ = os.RemoveAll(c.downloadDir)
	c.downloadDir = ""
}

// setEncoder stores the WAV encoder so kill can stop it.
func (c *runningCapture) setEncoder(cmd *exec.Cmd) {
	c.mu.Lock()
	c.encoder = cmd
	c.mu.Unlock()
}

// setErr records the first download or encode failure.
func (c *runningCapture) setErr(err error) {
	c.mu.Lock()
	if c.encodeErr == nil {
		c.encodeErr = err
	}
	c.mu.Unlock()
}

// waitDownloadedFile runs yt-dlp to a file, then encodes that file to WAV.
func (c *runningCapture) waitDownloadedFile() {
	srcErr := c.src.Wait()
	// A failed download has nothing for FFmpeg to read.
	if srcErr != nil {
		c.setErr(fmt.Errorf("plugin: yt-dlp: %w: %s", srcErr, tailLog(c.srcLog)))
		c.finished.Store(true)
		c.removeDownloadDir()
		return
	}
	media, err := findDownloadedMedia(c.downloadDir)
	// yt-dlp can exit 0 and still leave no playable file.
	if err != nil {
		c.setErr(err)
		c.finished.Store(true)
		c.removeDownloadDir()
		return
	}
	encoder := exec.Command(ffmpegPath(),
		"-hide_banner", "-nostdin", "-loglevel", "error",
		"-i", media,
		"-vn",
		"-ac", "2",
		"-ar", strconv.Itoa(c.sampleRate),
		"-f", "wav", "-y", c.path,
	)
	var encLog bytes.Buffer
	encoder.Stderr = &encLog
	c.setEncoder(encoder)
	if err := encoder.Start(); err != nil {
		c.setErr(fmt.Errorf("plugin: start encoder: %w", err))
		c.finished.Store(true)
		c.removeDownloadDir()
		return
	}
	err = encoder.Wait()
	c.removeDownloadDir()
	// The WAV is kept only when the encode exits cleanly.
	if err != nil {
		c.setErr(fmt.Errorf("plugin: wav encode: %w: %s", err, tailLog(&encLog)))
	}
	c.finished.Store(true)
}

// ffmpegPath is the ffmpeg binary on PATH.
func ffmpegPath() string {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "ffmpeg"
	}
	return path
}

// startFileCapture runs yt-dlp into a directory so SponsorBlock can cut the file.
func startFileCapture(argv []string, sampleRate int, path string) (*runningCapture, error) {
	dir, err := os.MkdirTemp(filepath.Dir(path), "download-")
	if err != nil {
		return nil, fmt.Errorf("plugin: capture directory: %w", err)
	}
	template := filepath.Join(dir, "audio.%(ext)s")
	fileArgv, err := rewriteStdoutOutput(argv, template)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	src := exec.Command(fileArgv[0], fileArgv[1:]...)
	logBuf := &bytes.Buffer{}
	src.Stdout = logBuf
	src.Stderr = logBuf
	if err := src.Start(); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("plugin: start capture: %w", err)
	}
	capture := &runningCapture{
		path:        path,
		src:         src,
		downloadDir: dir,
		sampleRate:  sampleRate,
		srcLog:      logBuf,
		remove:      os.Remove,
	}
	go capture.wait()
	return capture, nil
}

// captureRemovesSponsors reports argv that asks yt-dlp to cut SponsorBlock segments.
func captureRemovesSponsors(argv []string) bool {
	for _, arg := range argv {
		if arg == "--sponsorblock-remove" {
			return true
		}
	}
	return false
}

// rewriteStdoutOutput replaces a trailing "-o -" with the file template yt-dlp will write.
func rewriteStdoutOutput(argv []string, template string) ([]string, error) {
	out := append([]string(nil), argv...)
	for i := 0; i < len(out)-1; i++ {
		// "-o -" is the stdout form. SponsorBlock post-processing skips stdout.
		if out[i] == "-o" && out[i+1] == "-" {
			out[i+1] = template
			return out, nil
		}
	}
	return nil, fmt.Errorf("plugin: --sponsorblock-remove needs -o -")
}

// findDownloadedMedia returns the newest finished file yt-dlp left in dir.
func findDownloadedMedia(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("plugin: read download: %w", err)
	}
	var best string
	var bestTime time.Time
	for _, entry := range entries {
		// Nested directories are not the audio file.
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		// Partial and pre-cut files are not the audio the station should play.
		if strings.HasSuffix(name, ".part") || strings.HasSuffix(name, ".ytdl") || strings.Contains(name, ".uncut") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if best == "" || info.ModTime().After(bestTime) {
			best = filepath.Join(dir, name)
			bestTime = info.ModTime()
		}
	}
	if best == "" {
		return "", fmt.Errorf("plugin: yt-dlp wrote no audio file")
	}
	return best, nil
}

// tailLog is the end of a process log, short enough to store on an error.
func tailLog(buf *bytes.Buffer) string {
	if buf == nil {
		return ""
	}
	text := strings.TrimSpace(buf.String())
	if len(text) <= 2000 {
		return text
	}
	return text[len(text)-2000:]
}

// probeAudioDuration reads the container duration of a finished audio file.
func probeAudioDuration(path string) (time.Duration, error) {
	cmd := exec.Command("ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	)
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("plugin: probe duration: %w", err)
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0, fmt.Errorf("plugin: parse duration: %w", err)
	}
	if seconds <= 0 {
		return 0, fmt.Errorf("plugin: duration is empty")
	}
	return time.Duration(seconds * float64(time.Second)), nil
}
