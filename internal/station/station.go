package station

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/plugin"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// Station contains the state owned by one station.
//
// The station is intentionally a container rather than just a playhead.
// Future station-owned state, such as encoders and listeners, belongs here.
type Station struct {
	// ID uniquely identifies this station in the station store.
	ID string

	// Logger is scoped with the station ID for station-level diagnostics.
	Logger *slog.Logger

	// Playhead is the shared logical playback position for this station.
	Playhead *player.Playhead

	// Manifest is the manifest for the station.
	Manifest *Manifest

	// Queue manages upcoming, current, and previous songs.
	Queue *queue.Queue

	// Stream publishes encoded audio for the default mount. Tests may set
	// this without Start. Production stations fill it from audio_streams.
	Stream *stream.HTTPStream

	// mounts is every encoded listener output, default mount first.
	mounts []*mount

	// peakListeners is the high-water mark of ListenerCount.
	peakListeners atomic.Int64

	// lastClockDriver is the last mount that had listeners, used so that
	// mount can keep advancing the playhead during PauseAfter reconnects.
	lastClockDriver atomic.Value

	// advanceMu serializes queue advance when several mounts hit EOF.
	advanceMu sync.Mutex

	// playing fans out now-playing wakeups to websocket subscribers.
	playing *playingHub

	// songEventMu guards songEvent and songStarted.
	songEventMu sync.Mutex

	// songEvent is the reason for the rewind currently in progress.
	songEvent PlayingEvent

	// songStarted is true after the playhead has loaded its first song.
	songStarted bool

	// startOnce ensures Start launches workers only once.
	startOnce sync.Once

	// stopOnce ensures Stop closes the stop channel only once.
	stopOnce sync.Once

	// stop is closed to ask background workers to exit.
	stop chan struct{}

	// fillWake tells the queue filler that the next queue may have a free slot.
	fillWake chan struct{}

	// wg waits for queue and stream workers during Stop.
	wg sync.WaitGroup

	// plugins runs Lua source plugins. Nil when the manifest has no plugins_dir.
	plugins *plugin.Host

	// voteMu guards the vote-skip tally for the current song.
	voteMu sync.Mutex
	// voteEpoch is the playhead song epoch the tally belongs to.
	voteEpoch uint64
	// voters is one entry per browser that has voted on voteEpoch.
	voters map[string]struct{}
	// voteSkipped is set once this epoch has already been skipped.
	voteSkipped bool
	// voteListeners overrides ListenerCount in tests.
	voteListeners func() int

	// SongCount is the number of songs discovered by the station. Updated by the queue worker.
	SongCount atomic.Uint64
}
