package stations

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/internal/station"
)

// serverStartedAt is the process monotonic-clock origin used for uptime
// snapshots. time.Since uses a monotonic component when available.
var serverStartedAt = time.Now()

// PlayingResponse is the now-playing snapshot for GET /stations/{id}/playing
// and websocket messages on GET /stations/{id}/ws.
//
// Current and Queue are copies of queue.Song (ffmpeg.Metadata). Playhead
// clock fields live on this envelope, not on a parallel track DTO.
//
// Position, SongEpoch, and Current describe the station live edge (what the
// encoder playhead is doing now). They do not describe what a listener hears
// on a single long-lived GET /listen connection: progressive HTTP clients
// decode into a browser buffer that can lag the live edge by minutes while
// the same TCP body stays open. UI or logic that must match heard audio should
// use in-band timing (ICY metadata at playback for goradio) rather than this
// snapshot alone. See demo/now_playing/README.md and pkg/stream "Client-side
// buffer (progressive HTTP limitation)".
type PlayingResponse struct {
	// StationID is the station this snapshot belongs to.
	StationID string `json:"station_id"`
	// ServerTime is when this snapshot was taken on the station clock, in UTC.
	ServerTime time.Time `json:"server_time"`
	// ServerUptime is the server process uptime at snapshot time, in milliseconds.
	ServerUptime int64 `json:"server_uptime"`
	// Playing is true when the shared playhead is advancing.
	Playing bool `json:"playing"`
	// Listeners is how many HTTP /listen bodies are open. Without ?stream=
	// this is the station total; with ?stream= it is that mount only.
	Listeners int `json:"listeners"`
	// Stream is the audio_streams key when the client passed ?stream=.
	Stream string `json:"stream,omitempty"`
	// StreamListeners is the /listen count keyed by audio_streams name.
	StreamListeners map[string]int `json:"stream_listeners,omitempty"`
	// SongEpoch increments each time a new song is rewound onto the playhead.
	SongEpoch uint64 `json:"song_epoch"`
	// StartedAt is when position 0 of the current song occurred on the
	// playhead clock. Omit when unknown.
	StartedAt *time.Time `json:"started_at,omitempty"`
	// Position is how far the playhead has advanced into the current song.
	Position *int64 `json:"position,omitempty"`
	// PositionStr is the position in string format (MM:SS).
	PositionStr string `json:"position_str,omitempty"`
	// Remaining is audible length minus Position. Omit when unknown.
	Remaining *int64 `json:"remaining,omitempty"`
	// RemainingStr is the remaining time in string format (MM:SS).
	RemainingStr string `json:"remaining_str,omitempty"`
	// Duration is the audible duration of the current song. Omit when unknown.
	Duration *int64 `json:"duration,omitempty"`
	// DurationStr is the duration in string format (MM:SS).
	DurationStr string `json:"duration_str,omitempty"`
	// Current is the song on the playhead. It is nil when nothing is loaded.
	Current *queue.Song `json:"current"`
	// Queue is the upcoming and recently finished songs around Current.
	Queue PlayingQueue `json:"queue"`
}

// PlayingQueue is the upcoming and recently finished songs around the current track.
type PlayingQueue struct {
	// Next is upcoming songs in play order.
	Next []*queue.Song `json:"next"`
	// Previous is finished songs, most recently finished first.
	Previous []*queue.Song `json:"previous"`
}

// NewPlayingResponse builds a now-playing snapshot from station state.
// streamName selects a mount for listener counts; empty uses the station total.
func NewPlayingResponse(current *station.Station, streamName string) PlayingResponse {
	resp := PlayingResponse{
		ServerTime:   time.Now().UTC(),
		ServerUptime: time.Since(serverStartedAt).Milliseconds(),
		Queue: PlayingQueue{
			Next:     []*queue.Song{},
			Previous: []*queue.Song{},
		},
	}
	if current == nil {
		return resp
	}

	resp.StationID = current.ID

	var songs queue.Snapshot
	if current.Queue != nil {
		songs = current.Queue.Snapshot()
		resp.Queue.Next = copySongs(songs.Next)
		resp.Queue.Previous = copySongs(songs.Previous)
	}

	if current.Playhead != nil {
		snap := current.Playhead.Snapshot()
		resp.Playing = snap.Playing
		resp.SongEpoch = snap.SongEpoch
		if !snap.StartedAt.IsZero() {
			started := snap.StartedAt.UTC()
			resp.StartedAt = &started
		}
		if snap.HasSong {
			position := snap.Position.Milliseconds()
			if position < 0 {
				position = 0
			}
			resp.Position = &position
			if !player.IsNilRemaining(snap.Remaining) {
				remaining := snap.Remaining.Milliseconds()
				if remaining < 0 {
					remaining = 0
				}
				resp.Remaining = &remaining
				resp.RemainingStr = formatMillisDuration(remaining)

				duration := remaining + position
				resp.Duration = &duration
				resp.DurationStr = formatMillisDuration(duration)
			}

			resp.PositionStr = formatMillisDuration(position)
		}
	}
	resp.StreamListeners = current.StreamListenerCounts()
	if streamName == "" && current.Manifest != nil {
		streamName = current.Manifest.DefaultStreamName()
	}
	if streamName != "" {
		resp.Stream = streamName
		if httpStream, ok := current.HTTPStream(streamName); ok {
			resp.Listeners = httpStream.ClientCount()
		} else {
			resp.Listeners = 0
		}
	} else {
		resp.Listeners = current.ListenerCount()
	}

	resp.Current = copySong(songs.Current)
	if resp.Current != nil && current.Manifest != nil {
		if cfg, ok := current.Manifest.AudioStreamNamed(streamName); ok {
			resp.Current.MimeType = cfg.Format.MimeType()
		} else if cfg := current.Manifest.DefaultAudioStream(); cfg != nil {
			resp.Current.MimeType = cfg.Format.MimeType()
		}
	}
	return resp
}

// ServePlaying writes the currently playing song, playhead clock, and queues
// as JSON.
func (h *Handler) ServePlaying(w http.ResponseWriter, r *http.Request) {
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		stationID = stationIDFromPath(r.URL.Path)
	}

	current, ok := h.store.Get(stationID)
	if !ok || current == nil {
		http.NotFound(w, r)
		return
	}

	streamName, err := requestedStreamName(r, current)
	if err != nil {
		http.Error(w, errUnknownStream.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(NewPlayingResponse(current, streamName)); err != nil {
		http.Error(w, "failed to encode now playing", http.StatusInternalServerError)
	}
}

// copySongs copies non-nil songs so JSON encoding cannot race with the queue.
func copySongs(songs []*queue.Song) []*queue.Song {
	if len(songs) == 0 {
		return []*queue.Song{}
	}
	out := make([]*queue.Song, 0, len(songs))
	for _, song := range songs {
		if copied := copySong(song); copied != nil {
			out = append(out, copied)
		}
	}
	return out
}

// copySong duplicates song metadata and nested artwork/silence structs.
func copySong(song *queue.Song) *queue.Song {
	if song == nil {
		return nil
	}
	out := *song
	// Copy nested structs so later queue writes cannot change this snapshot.
	if song.Artwork != nil {
		art := *song.Artwork
		out.Artwork = &art
	}
	if song.Silence != nil {
		sil := *song.Silence
		out.Silence = &sil
	}
	return &out
}

// formatMillisDuration formats a millisecond duration as MM:SS.
func formatMillisDuration(millis int64) string {
	d := time.Duration(millis) * time.Millisecond

	minutes := d / time.Minute
	seconds := (d % time.Minute) / time.Second

	return fmt.Sprintf("%02dm%02ds", minutes, seconds)
}
