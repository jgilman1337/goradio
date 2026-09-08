package station

import (
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/ringbuffer"
)

// Song is a wrapper around the ffmpeg.Metadata type.
// The FFmpeg library in use is 1 layer deep, and is not intended to be used directly.
type Song = ffmpeg.Metadata

// Queue is a queue of songs.
type Queue struct {
	// CurrentSong is the current song in the queue.
	CurrentSong *Song
	// NextSongs is a fixed queue of the next songs in the queue.
	NextSongs *ringbuffer.RingBuffer[*Song]
	// PrevSongs is a fixed queue of the previous songs in the queue.
	PrevSongs *ringbuffer.RingBuffer[*Song]

	// songDir is the directory containing the songs.
	songDir string
	// prevQueueSize is the size of the previous queue.
	prevQueueSize int
	// nextQueueSize is the size of the next queue.
	nextQueueSize int
}

// NewQueue creates a new queue.
func NewQueue(songDir string, prevQueueSize int, nextQueueSize int) *Queue {
	//Create the fixed queues.
	prevSongs := ringbuffer.New[*Song](prevQueueSize)
	nextSongs := ringbuffer.New[*Song](nextQueueSize)

	return &Queue{
		songDir:       songDir,
		prevQueueSize: prevQueueSize,
		nextQueueSize: nextQueueSize,
		PrevSongs:     prevSongs,
		NextSongs:     nextSongs,
	}
}
