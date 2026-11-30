package plugin

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"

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
	// encoder decodes src and writes a WAV file, applying the sponsor filter.
	encoder *exec.Cmd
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

// startCapture pipes argv into FFmpeg and writes a WAV file to path.
func startCapture(argv []string, filter string, sampleRate int, path string) (*runningCapture, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("plugin: capture argv is empty")
	}
	if sampleRate <= 0 {
		return nil, fmt.Errorf("plugin: capture sample rate is required")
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
	if c.src != nil && c.src.Process != nil {
		_ = c.src.Process.Kill()
	}
	if c.encoder != nil && c.encoder.Process != nil {
		_ = c.encoder.Process.Kill()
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

// removeFile deletes the audio file once.
func (c *runningCapture) removeFile() {
	if c.path == "" || c.remove == nil {
		return
	}
	_ = c.remove(c.path)
	c.path = ""
}

// ffmpegPath is the ffmpeg binary on PATH.
func ffmpegPath() string {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "ffmpeg"
	}
	return path
}
