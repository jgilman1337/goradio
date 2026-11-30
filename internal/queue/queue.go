package queue

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/ringbuffer"
)

// Config configures a song queue.
type Config struct {
	// SongDir is the station data directory walked for audio files.
	SongDir string
	// PrevQueueSize is the capacity of the previous-song ring buffer.
	PrevQueueSize int
	// NextQueueSize is the capacity of the next-song ring buffer.
	NextQueueSize int
	// Artwork is optional station fallback cover copied onto songs that have none.
	Artwork *ffmpeg.Artwork
	// AlwaysFallback replaces embedded song artwork with Artwork when true.
	AlwaysFallback bool
	// StreamMime is the station /listen Content-Type stamped onto each song.
	StreamMime string
	// PlaybackSpeed is the FFmpeg tempo for library and filler tracks.
	// Plugin items keep the rate stored on the song. 0 and 1 leave audio unchanged.
	PlaybackSpeed float64
	// IsAudioFile reports whether a file extension is a library audio type.
	// Station queues use IsAcceptedSongExtension, not pkg/atypes.
	IsAudioFile func(ext string) bool
	// StationID is the station that owns this queue; used in scan logs.
	StationID string
	// Logger receives library-scan debug and empty-library warnings.
	Logger *slog.Logger
}

// Queue is a queue of songs containing the current song and the next and
// previous songs. The queue is responsible for managing the queue of songs
// and fully resolving the song metadata (including artwork bytes).
type Queue struct {
	// mu protects CurrentSong and the next/prev ring buffers during Play.
	mu sync.RWMutex

	// CurrentSong is the current song in the queue.
	CurrentSong *Song
	// NextSongs is a fixed queue of the next songs in the queue.
	NextSongs *ringbuffer.RingBuffer[*Song]
	// PrevSongs is a fixed queue of the previous songs in the queue.
	PrevSongs *ringbuffer.RingBuffer[*Song]

	// songDir is the station data directory walked by LoadNext.
	songDir string
	// artwork is station fallback cover copied onto songs without art.
	artwork *ffmpeg.Artwork
	// alwaysFallback replaces embedded song artwork with the station artwork.
	alwaysFallback bool
	// streamMime is the station output MIME type copied onto queued songs.
	streamMime string
	// playbackSpeed is copied onto library and filler songs so the encoder and playhead agree.
	playbackSpeed float64
	// isAudioFile reports whether a path extension is playable.
	isAudioFile func(ext string) bool
	// prevQueueSize is the configured previous-queue capacity.
	prevQueueSize int
	// nextQueueSize is the configured next-queue capacity.
	nextQueueSize int

	// onSongCountChange receives the number of songs found during a library scan.
	onSongCountChange func(count int)
	// onRetire is called when a plugin song leaves the playhead.
	onRetire func(*Song)
	// skipRefill stops Play from scanning the library into the next queue.
	// Plugin stations fill that queue themselves.
	skipRefill bool
	// stationID is copied onto library-scan log records.
	stationID string
	// logger is optional; nil skips scan logs (tests).
	logger *slog.Logger
	// lastEmptyScan is Unix nano of the last empty library walk. Zero means
	// the library has never been empty or songs were found since.
	lastEmptyScan atomic.Int64
}

// Snapshot is a consistent view of the current, upcoming, and previous songs.
// Previous songs are ordered most recently finished first. Next songs are in
// play order.
type Snapshot struct {
	// Current is the song on the playhead.
	Current *Song
	// Next is upcoming songs in play order.
	Next []*Song
	// Previous is finished songs, most recently finished first.
	Previous []*Song
}

// New creates a new queue.
func New(config Config) *Queue {
	// Overwrite oldest history when prev is full; the next buffer is also
	// overwrite so a stalled consumer cannot block LoadNext forever.
	prevSongs := ringbuffer.New[*Song](config.PrevQueueSize).SetOverwrite(true)
	nextSongs := ringbuffer.New[*Song](config.NextQueueSize).SetOverwrite(true)

	return &Queue{
		songDir:        config.SongDir,
		artwork:        config.Artwork,
		alwaysFallback: config.AlwaysFallback,
		streamMime:     config.StreamMime,
		playbackSpeed:  config.PlaybackSpeed,
		isAudioFile:    config.IsAudioFile,
		prevQueueSize:  config.PrevQueueSize,
		nextQueueSize:  config.NextQueueSize,
		stationID:      config.StationID,
		logger:         config.Logger,
		PrevSongs:      prevSongs,
		NextSongs:      nextSongs,
	}
}

// SetSongCountCallback registers a callback for discovered library counts.
func (q *Queue) SetSongCountCallback(callback func(count int)) {
	if q == nil {
		return
	}
	q.onSongCountChange = callback
}

// SetOnRetire registers a callback for songs that leave the playhead.
// Plugin hosts use it to delete session audio after the last reader closes.
func (q *Queue) SetOnRetire(callback func(*Song)) {
	if q == nil {
		return
	}
	q.onRetire = callback
}

// SetSkipLibraryRefill stops Play from loading a library song into the next queue.
func (q *Queue) SetSkipLibraryRefill(skip bool) {
	if q == nil {
		return
	}
	q.skipRefill = skip
}

// Current returns the song currently loaded for playback.
func (q *Queue) Current() *Song {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.CurrentSong
}

// CurrentSongPath returns the filesystem path of the current song.
func (q *Queue) CurrentSongPath() string {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return songPath(q.CurrentSong)
}

// EnqueueNext appends a song to the upcoming queue, applying fallback
// artwork and metadata defaults if the song has none.
func (q *Queue) EnqueueNext(song *Song) error {
	// Stamp fallback art before the ring buffer takes the song.
	q.finalizeSong(song)
	return q.NextSongs.TryWriteOne(song)
}

// EnqueuePrev appends a song to the previous queue, applying fallback
// artwork and metadata defaults if the song has none.
func (q *Queue) EnqueuePrev(song *Song) error {
	// Stamp fallback art before the ring buffer takes the song.
	q.finalizeSong(song)
	return q.PrevSongs.TryWriteOne(song)
}

// HasCurrentSong reports whether a song is currently loaded for playback.
func (q *Queue) HasCurrentSong() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.CurrentSong != nil
}

// SetCurrent installs the playing song, applying fallback artwork and
// metadata defaults if needed.
func (q *Queue) SetCurrent(song *Song) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.setCurrent(song)
}

// PeekNext returns the next queued song without dequeuing it.
func (q *Queue) PeekNext() *Song {
	if q == nil {
		return nil
	}
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.NextSongs == nil || q.NextSongs.IsEmpty() {
		return nil
	}
	var peek [1]*Song
	if _, err := q.NextSongs.Peek(peek[:1]); err != nil || peek[0] == nil {
		return nil
	}
	return peek[0]
}

// Snapshot copies queue membership under one lock so HTTP and websocket
// handlers cannot see a song in both current and next during Play.
func (q *Queue) Snapshot() Snapshot {
	if q == nil {
		// HTTP handlers may read a station with no queue yet.
		return Snapshot{}
	}

	q.mu.RLock()
	defer q.mu.RUnlock()

	next := collectSongs(q.NextSongs)
	previous := collectSongs(q.PrevSongs)
	// PrevSongs is oldest-first in the ring; listeners want newest first.
	for i, j := 0, len(previous)-1; i < j; i, j = i+1, j-1 {
		previous[i], previous[j] = previous[j], previous[i]
	}

	return Snapshot{
		Current:  q.CurrentSong,
		Next:     next,
		Previous: previous,
	}
}

// setCurrent is the unlocked form used by Play, which already holds q.mu.
func (q *Queue) setCurrent(song *Song) {
	q.finalizeSong(song)
	q.CurrentSong = song
}

// collectSongs copies non-nil songs from a ring buffer in insertion order.
func collectSongs(buf *ringbuffer.RingBuffer[*Song]) []*Song {
	if buf == nil {
		return nil
	}
	songs := make([]*Song, 0, buf.Length())
	for song := range buf.All() {
		if song != nil {
			// Skip holes so HTTP snapshots never include a nil song pointer.
			songs = append(songs, song)
		}
	}
	return songs
}
