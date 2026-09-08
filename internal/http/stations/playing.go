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

// PlayingResponse is the now-playing snapshot for GET /stations/{id}/playing
// and websocket messages on GET /stations/{id}/ws.
//
// ServerTime and Duration.PositionMS are the station encoder clock, not a
// listener's speakers. Audio clients interpolate from StartedAt (or
// position_ms + (now - server_time) as a fallback) while Playing, then
// subtract their playback buffer so the UI matches what they hear.
// SongEpoch increments on every Rewind: when it changes, drop the old
// delay estimate and re-anchor. Listeners that hit /listen EOF should send
// {"type":"caught_up"} and treat that reply as the speaker sync instead of
// applying a new epoch as soon as the encoder moves on.
type PlayingResponse struct {
	// StationID is the station this snapshot belongs to.
	StationID string `json:"station_id"`
	// ServerTime is when this snapshot was taken on the station clock, in UTC.
	// It is not when a listener will hear this state.
	ServerTime time.Time `json:"server_time"`
	// Playing is true when the shared playhead is advancing.
	Playing bool `json:"playing"`
	// Listeners is how many HTTP /listen bodies are open. It is not whether
	// a browser tab is paused, and it does not start or stop the station.
	Listeners int `json:"listeners"`
	// SongEpoch increments each time a new song is rewound onto the playhead.
	// Clients treat a change as a hard resync point.
	SongEpoch uint64 `json:"song_epoch"`
	// StartedAt is when position 0 of the current song occurred on the
	// playhead clock. Pause and seek reanchor it. Omit when unknown.
	StartedAt *time.Time `json:"started_at,omitempty"`
	// Current is the song on the playhead. It is nil when nothing is loaded.
	Current *PlayingTrack `json:"current"`
	// Queue is the upcoming and recently finished songs around Current.
	Queue PlayingQueue `json:"queue"`
}

// PlayingQueue is the upcoming and recently finished songs around the current track.
type PlayingQueue struct {
	// Next is upcoming songs in play order.
	Next []PlayingTrack `json:"next"`
	// Previous is finished songs, most recently finished first.
	Previous []PlayingTrack `json:"previous"`
}

// PlayingTrack is song metadata plus a listener-facing clock.
// Duration is the audible track after leading and trailing silence are
// removed; the listener is not shown the source file's true length.
type PlayingTrack struct {
	// Title is the song title shown to listeners.
	Title string `json:"title,omitempty"`
	// Artist is the performing artist.
	Artist string `json:"artist,omitempty"`
	// Album is the album name.
	Album string `json:"album,omitempty"`
	// AlbumArtist is the album artist when it differs from Artist.
	AlbumArtist string `json:"album_artist,omitempty"`
	// Composer is the composer credit.
	Composer string `json:"composer,omitempty"`
	// Genre is the song genre.
	Genre string `json:"genre,omitempty"`
	// Copyright is the copyright notice.
	Copyright string `json:"copyright,omitempty"`
	// Date is the raw date tag from the file.
	Date string `json:"date,omitempty"`
	// Year is the release year when parsed from tags.
	Year int `json:"year,omitempty"`
	// Track is the raw track tag (for example "3/12").
	Track string `json:"track,omitempty"`
	// TrackNumber is the numeric track index.
	TrackNumber int `json:"track_number,omitempty"`
	// Disc is the raw disc tag.
	Disc string `json:"disc,omitempty"`
	// DiscNumber is the numeric disc index.
	DiscNumber int `json:"disc_number,omitempty"`
	// Failed is true when this track was skipped because it could not be encoded.
	Failed bool `json:"failed,omitempty"`
	// Path is the station-relative or filesystem path of the audio file.
	Path string `json:"path,omitempty"`
	// MimeType is the audio MIME type of the source file when known.
	MimeType string `json:"mime_type,omitempty"`
	// Artwork is cover art for this track, if any.
	Artwork *PlayingArtwork `json:"artwork,omitempty"`
	// Duration is the audible clock for this track.
	Duration PlayingDuration `json:"duration"`
}

// PlayingDuration is the audible clock for a track, in milliseconds.
// Position and remaining are set only on the current song and use the same
// playhead listeners hear.
type PlayingDuration struct {
	// TotalMS is the audible length after silence trim.
	TotalMS int64 `json:"total_ms"`
	// PositionMS is how far the shared playhead has advanced into TotalMS.
	PositionMS *int64 `json:"position_ms,omitempty"`
	// RemainingMS is TotalMS minus PositionMS, clamped at zero.
	RemainingMS *int64 `json:"remaining_ms,omitempty"`
}

// PlayingArtwork describes track art. Data is raw cover bytes; JSON encodes
// them as base64. Clients wrap that with mime_type into a data URL for <img>.
type PlayingArtwork struct {
	// MimeType is the image MIME type of Data.
	MimeType string `json:"mime_type,omitempty"`
	// Width is the cover width in pixels.
	Width int `json:"width,omitempty"`
	// Height is the cover height in pixels.
	Height int `json:"height,omitempty"`
	// Data is raw cover bytes; JSON encodes them as base64.
	Data []byte `json:"data,omitempty"`
}

// NewPlayingResponse builds a now-playing snapshot from station state.
// HTTP GET /playing and the websocket handler both call this so they emit
// the same JSON shape. A nil station still returns empty next/previous
// arrays instead of JSON nulls.
func NewPlayingResponse(current *station.Station) PlayingResponse {
	// Stamp the origin time first so position interpolation is measured
	// from the same instant as this payload.
	resp := PlayingResponse{
		ServerTime: time.Now().UTC(),
		Queue: PlayingQueue{
			Next:     []PlayingTrack{},
			Previous: []PlayingTrack{},
		},
	}

	// Nothing to snapshot when the station is missing.
	if current == nil {
		return resp
	}

	resp.StationID = current.ID

	// Copy queue membership under the queue lock, then map songs into the
	// public track shape. Queued tracks do not get playhead fields.
	var songs queue.Snapshot
	if current.Queue != nil {
		songs = current.Queue.Snapshot()
		resp.Queue.Next = playingTracks(songs.Next)
		resp.Queue.Previous = playingTracks(songs.Previous)
	}

	// Copy playhead clock under one lock so Playing and Position cannot
	// tear across a pause or rewind. HTTP listener count lives on the
	// stream, not the playhead: a paused tab must not stop the station.
	var playhead *player.Snapshot
	if current.Playhead != nil {
		snap := current.Playhead.Snapshot()
		playhead = &snap
		resp.Playing = snap.Playing
		resp.SongEpoch = snap.SongEpoch
		if !snap.StartedAt.IsZero() {
			started := snap.StartedAt.UTC()
			resp.StartedAt = &started
		}
	}
	if current.Stream != nil {
		resp.Listeners = current.Stream.ClientCount()
	}

	// Current is the only track that receives position and remaining.
	resp.Current = playingTrack(songs.Current, playhead)
	return resp
}

// ServePlaying writes the currently playing song, playhead clock, and queues
// as JSON. Each request is a fresh snapshot; clients that need push updates
// should use GET /stations/{id}/ws instead of polling.
func (h *Handler) ServePlaying(w http.ResponseWriter, r *http.Request) {
	// Prefer Chi's {id} param; fall back to parsing the path for callers
	// that hit the handler without the route context.
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		stationID = stationIDFromPath(r.URL.Path)
	}

	// Unknown stations are 404, same as info and listen.
	current, ok := h.store.Get(stationID)
	if !ok || current == nil {
		http.NotFound(w, r)
		return
	}

	// no-store keeps browsers from caching a moving playhead.
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(NewPlayingResponse(current)); err != nil {
		http.Error(w, "failed to encode now playing", http.StatusInternalServerError)
	}
}

// playingTracks maps a queue slice to public tracks. Nil songs are skipped.
// An empty input still returns a non-nil slice so JSON encodes [] not null.
func playingTracks(songs []*queue.Song) []PlayingTrack {
	if len(songs) == 0 {
		return []PlayingTrack{}
	}

	out := make([]PlayingTrack, 0, len(songs))
	for _, song := range songs {
		// Pass a nil playhead so queued tracks only expose total length.
		if track := playingTrack(song, nil); track != nil {
			out = append(out, *track)
		}
	}
	return out
}

// playingTrack copies one queue-finalized song into the listener-facing payload.
// playhead is set only for the current song; queued tracks omit position.
func playingTrack(song *queue.Song, playhead *player.Snapshot) *PlayingTrack {
	if song == nil {
		return nil
	}

	// Use the trimmed audible length, not the source file duration.
	total := song.PlayableDuration().Milliseconds()
	track := &PlayingTrack{
		Title:       song.Title,
		Artist:      song.Artist,
		Album:       song.Album,
		AlbumArtist: song.AlbumArtist,
		Composer:    song.Composer,
		Genre:       song.Genre,
		Copyright:   song.Copyright,
		Date:        song.Date,
		Year:        song.Year,
		Track:       song.Track,
		TrackNumber: song.TrackNumber,
		Disc:        song.Disc,
		DiscNumber:  song.DiscNumber,
		Failed:      song.PlaybackFailed,
		Path:        song.Path,
		MimeType:    song.MimeType,
		Artwork:     playingArtwork(song.Artwork),
		Duration: PlayingDuration{
			TotalMS: total,
		},
	}

	// Attach the shared clock only when this is the playing song.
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

// playingArtwork copies finalized cover metadata and bytes into the payload.
// This handler does not build a data URL; the client does that.
func playingArtwork(art *ffmpeg.Artwork) *PlayingArtwork {
	if art == nil {
		return nil
	}
	return &PlayingArtwork{
		MimeType: art.MimeType,
		Width:    art.Width,
		Height:   art.Height,
		Data:     art.Data,
	}
}
