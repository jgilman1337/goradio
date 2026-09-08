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
