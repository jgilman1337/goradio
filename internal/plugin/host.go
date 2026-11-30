package plugin

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/imagemagick"
	lua "github.com/yuin/gopher-lua"
)

// httpTimeout is the limit for SponsorBlock, thumbnails, and other plugin HTTP calls.
const httpTimeout = 30 * time.Second

// Config opens a plugin host for one station.
type Config struct {
	// StationID names the temp directory and log records.
	StationID string
	// Dir is the Lua script directory. Empty means this station has no plugins.
	Dir string
	// Plugins is the dial map from the station manifest.
	Plugins map[string]map[string]any
	// Logger receives script and capture diagnostics. Nil uses slog.Default.
	Logger *slog.Logger
	// ArtworkWidth is the thumbnail width in pixels.
	ArtworkWidth int
	// ArtworkHeight is the thumbnail height in pixels.
	ArtworkHeight int
	// OnReady is called when a capture has enough PCM to play.
	OnReady func()
}

// Host runs a station's Lua source plugins and the captures they submit.
type Host struct {
	// stationID is copied onto the temp directory name.
	stationID string
	// dir is the Lua script directory.
	dir string
	// plugins is the dial map keyed by script name.
	plugins map[string]map[string]any
	// logger is the station logger.
	logger *slog.Logger
	// artworkWidth is the thumbnail width passed to ImageMagick.
	artworkWidth int
	// artworkHeight is the thumbnail height passed to ImageMagick.
	artworkHeight int
	// onReady wakes the station queue filler.
	onReady func()
	// tempDir holds session PCM files.
	tempDir string
	// names are the Lua script stems in dir.
	names []string

	// mu protects the queues and the blocked-id set.
	mu sync.Mutex
	// ready holds captures that can be enqueued.
	ready []*runningCapture
	// scheduled holds captures the station has taken but not started.
	scheduled []*runningCapture
	// inflight is the number of captures not yet ready or failed.
	inflight int
	// blocked ids cannot be submitted again during this process.
	blocked map[string]struct{}
	// bySong finds the capture for a queue song pointer.
	bySong map[*ffmpeg.Metadata]*runningCapture
	// all is every capture started, so Close can kill leftovers.
	all []*runningCapture
	// closed refuses new submits.
	closed bool

	// wg waits for script goroutines.
	wg sync.WaitGroup
	// stop is the station stop channel. Nil until Start.
	stop <-chan struct{}
}

// script is one Lua file and the state that runs it.
type script struct {
	// host receives submits and answers ready/inflight queries.
	host *Host
	// name is the file stem and the dial-map key.
	name string
	// path is the Lua file.
	path string
	// stop ends sleep, exec, and running().
	stop <-chan struct{}
	// logger includes the script name.
	logger *slog.Logger
}

// Open validates scripts and creates the session temp directory.
// Start launches the scripts. Close kills captures and removes the directory.
func Open(config Config) (*Host, error) {
	if config.Dir == "" {
		return nil, nil
	}
	if err := Validate(config.Dir, config.Plugins); err != nil {
		return nil, err
	}
	logger := config.Logger
	if logger == nil {
		logger = slog.Default()
	}
	tempDir, err := os.MkdirTemp(os.TempDir(), "goradio-"+safeID(config.StationID)+"-")
	if err != nil {
		return nil, fmt.Errorf("plugin: temp dir: %w", err)
	}

	entries, err := os.ReadDir(config.Dir)
	if err != nil {
		_ = os.RemoveAll(tempDir)
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".lua") {
			continue
		}
		names = append(names, strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())))
	}

	return &Host{
		stationID:     config.StationID,
		dir:           config.Dir,
		plugins:       config.Plugins,
		logger:        logger,
		artworkWidth:  config.ArtworkWidth,
		artworkHeight: config.ArtworkHeight,
		onReady:       config.OnReady,
		tempDir:       tempDir,
		names:         names,
		blocked:       map[string]struct{}{},
		bySong:        map[*ffmpeg.Metadata]*runningCapture{},
	}, nil
}

// Start runs each script until stop is closed.
func (h *Host) Start(stop <-chan struct{}) {
	if h == nil {
		return
	}
	h.stop = stop
	for _, name := range h.names {
		h.wg.Add(1)
		go h.runScript(name)
	}
}

// Close stops leftover downloads, waits for scripts, and deletes PCM files.
func (h *Host) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.closed = true
	captures := append([]*runningCapture(nil), h.all...)
	h.mu.Unlock()
	for _, capture := range captures {
		capture.kill()
	}
	h.wg.Wait()
	if h.tempDir != "" {
		_ = os.RemoveAll(h.tempDir)
	}
}

// Enabled reports whether any script is loaded.
func (h *Host) Enabled() bool {
	return h != nil && len(h.names) > 0
}

// ReadyCount is captures waiting to play plus captures the station has taken
// but not started. The playing song is not included.
func (h *Host) ReadyCount() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.ready) + len(h.scheduled)
}

// InflightCount is captures that have not yet buffered enough audio.
func (h *Host) InflightCount() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.inflight
}

// TakeReady removes the oldest ready song. The capture stays in ReadyCount
// until NoteCurrent, so the script does not download a replacement early.
func (h *Host) TakeReady() *ffmpeg.Metadata {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.ready) == 0 {
		return nil
	}
	capture := h.ready[0]
	h.ready = h.ready[1:]
	h.scheduled = append(h.scheduled, capture)
	return capture.song
}

// Restore puts a song back at the front of the ready queue when the station
// could not enqueue it.
func (h *Host) Restore(song *ffmpeg.Metadata) {
	if h == nil || song == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, capture := range h.scheduled {
		if capture.song != song {
			continue
		}
		h.scheduled = append(h.scheduled[:i], h.scheduled[i+1:]...)
		h.ready = append([]*runningCapture{capture}, h.ready...)
		return
	}
}

// NoteCurrent drops a song from the ahead-count once it is on the playhead.
func (h *Host) NoteCurrent(song *ffmpeg.Metadata) {
	if h == nil || song == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, capture := range h.scheduled {
		if capture.song != song {
			continue
		}
		h.scheduled = append(h.scheduled[:i], h.scheduled[i+1:]...)
		return
	}
}

// Retire deletes the PCM file once listeners have closed it.
func (h *Host) Retire(song *ffmpeg.Metadata) {
	if h == nil || song == nil {
		return
	}
	h.mu.Lock()
	capture := h.bySong[song]
	h.scheduled = dropCapture(h.scheduled, capture)
	h.mu.Unlock()
	if capture != nil {
		capture.retire()
	}
}

// runScript validates dials again and calls run(config) until it returns.
func (h *Host) runScript(name string) {
	defer h.wg.Done()
	state := lua.NewState()
	defer state.Close()

	runner := &script{
		host:   h,
		name:   name,
		path:   filepath.Join(h.dir, name+".lua"),
		stop:   h.stop,
		logger: h.logger.With("plugin", name),
	}
	registerAPI(state, runner)
	if err := state.DoFile(runner.path); err != nil {
		runner.logger.Error("failed to load plugin", "error", err)
		return
	}
	dials, err := callDials(state)
	if err != nil {
		runner.logger.Error("failed to read dials", "error", err)
		return
	}
	applied, err := applyDials(dials, h.plugins[name])
	if err != nil {
		runner.logger.Error("invalid dials", "error", err)
		return
	}
	fn := state.GetGlobal("run")
	if fn.Type() != lua.LTFunction {
		runner.logger.Error("run() is missing")
		return
	}
	config := state.NewTable()
	for key, value := range applied {
		config.RawSetString(key, goToLua(state, value))
	}
	if err := state.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}, config); err != nil {
		runner.logger.Error("plugin stopped", "error", err)
	}
}

// submit starts a capture and returns when the processes are running.
func (h *Host) submit(item submitItem) error {
	if strings.TrimSpace(item.ID) == "" {
		return fmt.Errorf("plugin: submit id is required")
	}
	if item.SampleRate <= 0 {
		item.SampleRate = 48000
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return fmt.Errorf("plugin: host is closed")
	}
	if _, exists := h.blocked[item.ID]; exists {
		h.mu.Unlock()
		return fmt.Errorf("plugin: %s is already queued", item.ID)
	}
	h.blocked[item.ID] = struct{}{}
	h.inflight++
	h.mu.Unlock()

	file, err := os.CreateTemp(h.tempDir, "capture-*.wav")
	if err != nil {
		h.failID(item.ID)
		return err
	}
	path := file.Name()
	_ = file.Close()

	capture, err := startCapture(item.Argv, item.Filter, item.SampleRate, path)
	if err != nil {
		_ = os.Remove(path)
		h.failID(item.ID)
		return err
	}

	song := &ffmpeg.Metadata{
		Title:         item.Title,
		Artist:        item.Artist,
		Album:         item.Album,
		Genre:         item.Genre,
		Year:          item.Year,
		TrackNumber:   item.TrackNumber,
		Duration:      time.Duration(item.DurationMS) * time.Millisecond,
		PlaybackSpeed: item.PlaybackSpeed,
		Path:          path,
		Filename:      item.Title,
		Plugin:        true,
		Artwork:       h.artworkFor(item),
	}
	capture.song = song
	capture.id = item.ID

	h.mu.Lock()
	h.bySong[song] = capture
	h.all = append(h.all, capture)
	h.mu.Unlock()
	go h.watch(capture)
	return nil
}

// watch moves capture onto the ready queue after FFmpeg finishes the WAV file.
// A capture that fails is dropped exactly once.
func (h *Host) watch(capture *runningCapture) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	defer func() {
		if !capture.ready.Load() {
			h.failCapture(capture)
		}
	}()
	for {
		if capture.done() {
			info, err := os.Stat(capture.path)
			// A completed non-empty WAV is a normal station input.
			if err == nil && info.Size() > 0 && !capture.failed() {
				// The file length wins over the submitted duration. SponsorBlock
				// cuts happen inside yt-dlp, so the metadata duration is too long.
				if duration, probeErr := probeAudioDuration(capture.path); probeErr == nil {
					capture.song.Duration = duration
				}
				h.markReady(capture)
			}
			return
		}
		select {
		case <-h.stop:
			capture.kill()
			return
		case <-ticker.C:
		}
	}
}

// markReady publishes a capture once.
func (h *Host) markReady(capture *runningCapture) {
	if !capture.ready.CompareAndSwap(false, true) {
		return
	}
	h.mu.Lock()
	if h.inflight > 0 {
		h.inflight--
	}
	h.ready = append(h.ready, capture)
	h.mu.Unlock()
	h.logger.Info("plugin item ready", "title", capture.song.Title, "path", capture.path)
	if h.onReady != nil {
		h.onReady()
	}
}

// failCapture drops a capture that exited before it was playable and allows
// the script to choose that id again.
func (h *Host) failCapture(capture *runningCapture) {
	if capture == nil || capture.ready.Load() {
		return
	}
	if !capture.dropped.CompareAndSwap(false, true) {
		return
	}
	h.mu.Lock()
	if h.inflight > 0 {
		h.inflight--
	}
	delete(h.blocked, capture.id)
	h.mu.Unlock()
	h.logger.Warn("plugin capture failed before it was playable", "path", capture.path)
	capture.kill()
	capture.removeFile()
}

// failID undoes the inflight reservation for an id that never started.
func (h *Host) failID(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.inflight > 0 {
		h.inflight--
	}
	delete(h.blocked, id)
}

// blockedID reports whether id was submitted successfully this session.
func (h *Host) blockedID(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.blocked[id]
	return ok
}

// artworkFor loads cover art from inline bytes or a URL.
// Inline bytes win when both are set, because the plugin already has the image.
func (h *Host) artworkFor(item submitItem) *ffmpeg.Artwork {
	if item.ArtworkBase64 != "" {
		raw, err := base64.StdEncoding.DecodeString(item.ArtworkBase64)
		if err != nil {
			h.logger.Warn("plugin artwork is not base64", "error", err)
		} else if art := h.normalizeArtwork(raw); art != nil {
			return art
		}
	}
	if item.ArtworkURL == "" {
		return nil
	}
	body, status, err := httpGet(h.stop, item.ArtworkURL)
	if err != nil || status != http.StatusOK || len(body) == 0 {
		h.logger.Warn("plugin artwork download failed", "url", item.ArtworkURL, "status", status, "error", err)
		return nil
	}
	return h.normalizeArtwork(body)
}

// normalizeArtwork resizes cover art for the player.
// When ImageMagick cannot convert the bytes, the original image is kept.
func (h *Host) normalizeArtwork(body []byte) *ffmpeg.Artwork {
	if len(body) == 0 {
		return nil
	}
	width := h.artworkWidth
	height := h.artworkHeight
	if width <= 0 {
		width = 512
	}
	if height <= 0 {
		height = 512
	}
	converted, err := imagemagick.ConvertBytes(body, imagemagick.FormatJPG, width, height)
	if err != nil {
		mime := http.DetectContentType(body)
		// A JPEG or PNG the converter rejected still belongs on the song.
		if !strings.HasPrefix(mime, "image/") {
			h.logger.Warn("plugin artwork could not be converted", "error", err)
			return nil
		}
		return &ffmpeg.Artwork{Data: body, MimeType: mime}
	}
	return &ffmpeg.Artwork{
		Data:     converted,
		MimeType: imagemagick.FormatJPG.MimeType(),
		Width:    width,
		Height:   height,
	}
}

// dropCapture removes one pointer from list.
func dropCapture(list []*runningCapture, capture *runningCapture) []*runningCapture {
	if capture == nil {
		return list
	}
	for i, item := range list {
		if item != capture {
			continue
		}
		return append(list[:i], list[i+1:]...)
	}
	return list
}

// safeID keeps the temp directory name free of path separators.
func safeID(id string) string {
	if id == "" {
		return "station"
	}
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' {
			return '-'
		}
		return r
	}, id)
}

// submitItem is the Go form of the table passed to goradio.submit.
type submitItem struct {
	// ID is the stable media id. Repeats are rejected for this session.
	ID string
	// Title is the listener-facing title.
	Title string
	// Artist is the uploader or channel name.
	Artist string
	// Album is optional extra labeling.
	Album string
	// Genre is the listener-facing genre.
	Genre string
	// Year is the release year. Zero means the plugin did not supply one.
	Year int
	// TrackNumber is the track number. Zero means the plugin did not supply one.
	TrackNumber int
	// DurationMS is the playable length after cuts.
	DurationMS int
	// PlaybackSpeed is the FFmpeg tempo for this item. 1 leaves it unchanged.
	PlaybackSpeed float64
	// ArtworkURL is an optional thumbnail the host downloads.
	ArtworkURL string
	// ArtworkBase64 is optional raw image bytes, standard base64.
	ArtworkBase64 string
	// Argv is the process whose stdout is decoded.
	Argv []string
	// Filter is an optional FFmpeg audio filter applied while decoding.
	Filter string
	// SampleRate is the PCM rate written to disk.
	SampleRate int
}

// httpGet performs a GET that ends when stop closes or the timeout elapses.
func httpGet(stop <-chan struct{}, url string) ([]byte, int, error) {
	ctx, cancel := contextWithStop(stop, httpTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "goradio")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

// contextWithStop cancels when stop is closed or the timeout elapses.
func contextWithStop(stop <-chan struct{}, timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	// A nil stop is only a timeout. Selecting on it would block this goroutine
	// until the timeout because a nil channel never delivers.
	if stop == nil {
		return ctx, cancel
	}
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}
