package queue

import (
	"sync"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/ringbuffer"
)

// Config configures a song queue.
type Config struct {
	SongDir       string
	PrevQueueSize int
	NextQueueSize int
	Artwork       *ffmpeg.Artwork
	IsAudioFile   func(ext string) bool
}

// Queue is a queue of songs containing the current song and the next and
// previous songs. The queue is responsible for managing the queue of songs
// and fully resolving the song metadata (including embedding the artwork).
type Queue struct {
	mu sync.RWMutex

	// CurrentSong is the current song in the queue.
	CurrentSong *Song
	// NextSongs is a fixed queue of the next songs in the queue.
	NextSongs *ringbuffer.RingBuffer[*Song]
	// PrevSongs is a fixed queue of the previous songs in the queue.
	PrevSongs *ringbuffer.RingBuffer[*Song]

	songDir       string
	artwork       *ffmpeg.Artwork
	isAudioFile   func(ext string) bool
	prevQueueSize int
	nextQueueSize int
}

// New creates a new queue.
func New(config Config) *Queue {
	prevSongs := ringbuffer.New[*Song](config.PrevQueueSize).SetOverwrite(true)
	nextSongs := ringbuffer.New[*Song](config.NextQueueSize).SetOverwrite(true)

	return &Queue{
		songDir:       config.SongDir,
		artwork:       config.Artwork,
		isAudioFile:   config.IsAudioFile,
		prevQueueSize: config.PrevQueueSize,
		nextQueueSize: config.NextQueueSize,
		PrevSongs:     prevSongs,
		NextSongs:     nextSongs,
	}
}

// SetCurrent installs the playing song, applying fallback artwork if needed.
func (q *Queue) SetCurrent(song *Song) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.setCurrent(song)
}

func (q *Queue) setCurrent(song *Song) {
	q.ensureArtwork(song)
	q.CurrentSong = song
}

// EnqueueNext appends a song to the upcoming queue, applying fallback artwork
// if the song has none.
func (q *Queue) EnqueueNext(song *Song) error {
	q.ensureArtwork(song)
	return q.NextSongs.TryWriteOne(song)
}

// EnqueuePrev appends a song to the previous queue, applying fallback artwork
// if the song has none.
func (q *Queue) EnqueuePrev(song *Song) error {
	q.ensureArtwork(song)
	return q.PrevSongs.TryWriteOne(song)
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

// HasCurrentSong reports whether a song is currently loaded for playback.
func (q *Queue) HasCurrentSong() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.CurrentSong != nil
}

// Snapshot is a consistent view of the current, upcoming, and previous songs.
// Previous songs are ordered most recently finished first. Next songs are in
// play order.
type Snapshot struct {
	Current  *Song
	Next     []*Song
	Previous []*Song
}

// Snapshot copies queue membership under one lock.
func (q *Queue) Snapshot() Snapshot {
	if q == nil {
		return Snapshot{}
	}

	q.mu.RLock()
	defer q.mu.RUnlock()

	next := collectSongs(q.NextSongs)
	previous := collectSongs(q.PrevSongs)
	for i, j := 0, len(previous)-1; i < j; i, j = i+1, j-1 {
		previous[i], previous[j] = previous[j], previous[i]
	}

	return Snapshot{
		Current:  q.CurrentSong,
		Next:     next,
		Previous: previous,
	}
}

func collectSongs(buf *ringbuffer.RingBuffer[*Song]) []*Song {
	if buf == nil {
		return nil
	}
	songs := make([]*Song, 0, buf.Length())
	for song := range buf.All() {
		if song != nil {
			songs = append(songs, song)
		}
	}
	return songs
}
