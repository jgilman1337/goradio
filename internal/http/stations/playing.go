package stations

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// PlayingResponse is the now-playing snapshot for GET /stations/{id}/playing.
// A future websocket handler at /stations/{id}/ws can send the same payload
// so a listener's UI stays aligned with the shared playhead.
type PlayingResponse struct {
	StationID  string        `json:"station_id"`
	ServerTime time.Time     `json:"server_time"`
	Playing    bool          `json:"playing"`
	Listeners  int           `json:"listeners"`
	Current    *PlayingTrack `json:"current"`
	Queue      PlayingQueue  `json:"queue"`
}

// PlayingQueue is the upcoming and recently finished songs.
type PlayingQueue struct {
	Next     []PlayingTrack `json:"next"`
	Previous []PlayingTrack `json:"previous"`
}

// PlayingTrack is song metadata plus a listener-facing clock.
// Duration is the audible track after leading and trailing silence are
// removed; the listener is not shown the source file's true length.
type PlayingTrack struct {
	Title       string          `json:"title,omitempty"`
	Artist      string          `json:"artist,omitempty"`
	Album       string          `json:"album,omitempty"`
	Genre       string          `json:"genre,omitempty"`
	Year        int             `json:"year,omitempty"`
	TrackNumber int             `json:"track_number,omitempty"`
	Filename    string          `json:"filename,omitempty"`
	MimeType    string          `json:"mime_type,omitempty"`
	Artwork     *PlayingArtwork `json:"artwork,omitempty"`
	Duration    PlayingDuration `json:"duration"`
}

// PlayingDuration is the audible clock for a track, in milliseconds.
// Position and remaining are set only on the current song and use the same
// playhead listeners hear.
type PlayingDuration struct {
	TotalMS     int64  `json:"total_ms"`
	PositionMS  *int64 `json:"position_ms,omitempty"`
	RemainingMS *int64 `json:"remaining_ms,omitempty"`
}

// PlayingArtwork describes track art without the pixel payload.
// The queue stamps station fallback onto songs that have no embedded art
// when they are enqueued, so this is present for listeners either way.
type PlayingArtwork struct {
	MimeType string `json:"mime_type,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
}

// NewPlayingResponse builds a now-playing snapshot from station state.
func NewPlayingResponse(current *station.Station) PlayingResponse {
	resp := PlayingResponse{
		ServerTime: time.Now().UTC(),
		Queue: PlayingQueue{
			Next:     []PlayingTrack{},
			Previous: []PlayingTrack{},
		},
	}
	if current == nil {
		return resp
	}

	resp.StationID = current.ID

	var songs queue.Snapshot
	if current.Queue != nil {
		songs = current.Queue.Snapshot()
		resp.Queue.Next = playingTracks(songs.Next)
		resp.Queue.Previous = playingTracks(songs.Previous)
	}

	var playhead *player.Snapshot
	if current.Playhead != nil {
		snap := current.Playhead.Snapshot()
		playhead = &snap
		resp.Playing = snap.Playing
		resp.Listeners = snap.Listeners
	}

	resp.Current = playingTrack(songs.Current, playhead)
	return resp
}

// ServePlaying writes the currently playing song, playhead clock, and queues.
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

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(NewPlayingResponse(current)); err != nil {
		http.Error(w, "failed to encode now playing", http.StatusInternalServerError)
	}
}

func playingTracks(songs []*queue.Song) []PlayingTrack {
	if len(songs) == 0 {
		return []PlayingTrack{}
	}
	out := make([]PlayingTrack, 0, len(songs))
	for _, song := range songs {
		if track := playingTrack(song, nil); track != nil {
			out = append(out, *track)
		}
	}
	return out
}

func playingTrack(song *queue.Song, playhead *player.Snapshot) *PlayingTrack {
	if song == nil {
		return nil
	}

	total := song.PlayableDuration().Milliseconds()
	track := &PlayingTrack{
		Title:       song.Title,
		Artist:      song.Artist,
		Album:       song.Album,
		Genre:       song.Genre,
		Year:        song.Year,
		TrackNumber: song.TrackNumber,
		Filename:    filenameOf(song),
		MimeType:    song.MimeType,
		Artwork:     playingArtwork(song.Artwork),
		Duration: PlayingDuration{
			TotalMS: total,
		},
	}

	if playhead != nil && playhead.HasSong {
		position := playhead.Position.Milliseconds()
		if position < 0 {
			position = 0
		}
		remaining := total - position
		if remaining < 0 {
			remaining = 0
		}
		track.Duration.PositionMS = &position
		track.Duration.RemainingMS = &remaining
	}

	return track
}

func playingArtwork(art *ffmpeg.Artwork) *PlayingArtwork {
	if art == nil {
		return nil
	}
	return &PlayingArtwork{
		MimeType: art.MimeType,
		Width:    art.Width,
		Height:   art.Height,
	}
}

func filenameOf(song *ffmpeg.Metadata) string {
	if song == nil {
		return ""
	}
	if song.Filename != "" {
		return song.Filename
	}
	return song.Path
}
