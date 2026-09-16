package stations_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// playingClock is a mutex-protected fake player.Clock for advancing playhead time.
type playingClock struct {
	// mu guards now.
	mu sync.Mutex
	// now is the current fake wall time.
	now time.Time
}

// Now returns the fake clock's current time.
func (c *playingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the fake clock forward by d.
func (c *playingClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// TestServePlayingUsesTrimmedDurationAndQueues returns audible length, queues, and fallback art.
func TestServePlayingUsesTrimmedDurationAndQueues(t *testing.T) {
	store := station.NewStore()
	const stationID = "playing-test-station"
	t.Cleanup(func() { store.Remove(stationID) })

	current := station.NewStationBuilderWithID(stationID).
		WithPlayheadConfig(player.Config{PauseAfter: 0}).
		Build()
	fallback := &ffmpeg.Artwork{
		MimeType: "image/jpeg",
		Width:    512,
		Height:   512,
		Data:     []byte("cover"),
	}
	current.Queue = queue.New(queue.Config{
		PrevQueueSize: 2,
		NextQueueSize: 2,
		Artwork:       fallback,
	})
	current.Queue.SetCurrent(&queue.Song{
		Title:    "Now",
		Artist:   "Lithu",
		Path:     "songs/now.mp3",
		Filename: "now.mp3",
		Duration: 120 * time.Second,
		Silence: &ffmpeg.Silence{
			SilenceStart: time.Second,
			SilenceEnd:   100 * time.Second,
		},
	})
	if err := current.Queue.EnqueueNext(&queue.Song{Title: "Later", Filename: "later.mp3", Duration: time.Minute}); err != nil {
		t.Fatalf("enqueue next: %v", err)
	}
	if err := current.Queue.EnqueuePrev(&queue.Song{Title: "Earlier", Filename: "earlier.mp3", Duration: time.Minute}); err != nil {
		t.Fatalf("enqueue prev: %v", err)
	}
	if err := current.Queue.EnqueuePrev(&queue.Song{Title: "Broken", Filename: "broken.mp3", Duration: time.Minute, PlaybackFailed: true}); err != nil {
		t.Fatalf("enqueue failed prev: %v", err)
	}
	current.Playhead.Rewind(current.Queue.CurrentSong.PlayableDuration())
	current.Playhead.Seek(10 * time.Second)

	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)

	req := httptest.NewRequest(http.MethodGet, "/stations/"+stationID+"/playing", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var got stationhttp.PlayingResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.StationID != stationID {
		t.Fatalf("station_id = %q", got.StationID)
	}
	if got.Listeners != 0 {
		t.Fatalf("listeners = %d, want 0 (no /listen body is open)", got.Listeners)
	}
	if got.Current == nil || got.Current.Title != "Now" {
		t.Fatalf("current = %+v", got.Current)
	}
	if got.Current.Duration != 120*time.Second {
		t.Fatalf("duration = %s, want 120s source length", got.Current.Duration)
	}
	if got.Current.Silence == nil || got.Current.Silence.SilenceStart != time.Second || got.Current.Silence.SilenceEnd != 100*time.Second {
		t.Fatalf("silence = %+v", got.Current.Silence)
	}
	if got.Position == nil || *got.Position != 10000 {
		t.Fatalf("position = %v, want 10000", got.Position)
	}
	if got.Remaining == nil || *got.Remaining != 89000 {
		t.Fatalf("remaining_ms = %v, want 89000", ptrMS(got.Remaining))
	}
	if got.Current.Path != "songs/now.mp3" {
		t.Fatalf("path = %q, want songs/now.mp3", got.Current.Path)
	}
	if got.Current.Filename != "now.mp3" {
		t.Fatalf("filename = %q, want now.mp3", got.Current.Filename)
	}
	if got.Current.Artwork == nil || got.Current.Artwork.MimeType != "image/jpeg" ||
		got.Current.Artwork.Width != 512 || got.Current.Artwork.Height != 512 {
		t.Fatalf("current artwork = %+v, want station fallback", got.Current.Artwork)
	}
	if string(got.Current.Artwork.Data) != "cover" {
		t.Fatalf("current artwork.data = %q, want cover bytes", got.Current.Artwork.Data)
	}
	if len(got.Queue.Next) != 1 || got.Queue.Next[0].Title != "Later" {
		t.Fatalf("next = %+v", got.Queue.Next)
	}
	if got.Queue.Next[0].Path != "later.mp3" {
		t.Fatalf("next path = %q, want later.mp3 from queue stamp", got.Queue.Next[0].Path)
	}
	if got.Queue.Next[0].Duration != time.Minute {
		t.Fatalf("next duration = %s, want 1m", got.Queue.Next[0].Duration)
	}
	if got.Queue.Next[0].Artwork == nil || got.Queue.Next[0].Artwork.MimeType != "image/jpeg" {
		t.Fatalf("next artwork = %+v, want station fallback", got.Queue.Next[0].Artwork)
	}
	if string(got.Queue.Next[0].Artwork.Data) != "cover" {
		t.Fatalf("next artwork.data = %q, want cover bytes", got.Queue.Next[0].Artwork.Data)
	}
	if len(got.Queue.Previous) != 2 || got.Queue.Previous[0].Title != "Broken" || !got.Queue.Previous[0].PlaybackFailed {
		t.Fatalf("previous[0] = %+v, want failed Broken", got.Queue.Previous)
	}
	if got.Queue.Previous[1].Title != "Earlier" || got.Queue.Previous[1].PlaybackFailed {
		t.Fatalf("previous[1] = %+v, want Earlier", got.Queue.Previous[1])
	}
}

// TestServePlayingUnknownStation returns 404 for an unknown station ID.
func TestServePlayingUnknownStation(t *testing.T) {
	router := chi.NewRouter()
	stationhttp.New(station.NewStore(), nil).RegisterRoutes(router)

	req := httptest.NewRequest(http.MethodGet, "/stations/missing/playing", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

// TestServePlayingIgnoresStreamSelector returns the station snapshot regardless
// of a ?stream= query parameter.
func TestServePlayingIgnoresStreamSelector(t *testing.T) {
	store := station.NewStore()
	const stationID = "playing-stream-test"
	t.Cleanup(func() { store.Remove(stationID) })

	current := station.NewStationBuilderWithID(stationID).Build()
	current.Manifest = &station.Manifest{
		ID: stationID,
		AudioStreams: map[string]*station.AudioStream{
			"opus_192": {Name: "opus_192", Default: true},
		},
		AudioStream: &station.AudioStream{Name: "opus_192", Default: true},
	}
	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)
	req := httptest.NewRequest(http.MethodGet, "/stations/"+stationID+"/playing?stream=nope", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

// TestServePlayingDurationStaysFlatWithoutPublishedAudio keeps a
// publish-driven playhead at zero until Advance commits encoded audio.
func TestServePlayingDurationStaysFlatWithoutPublishedAudio(t *testing.T) {
	store := station.NewStore()
	const stationID = "playing-clock-station"
	t.Cleanup(func() { store.Remove(stationID) })

	clock := &playingClock{now: time.Unix(0, 0)}
	current := station.NewStationBuilderWithID(stationID).
		WithPlayheadConfig(player.Config{PauseAfter: -1, Clock: clock}).
		Build()
	current.Queue = queue.New(queue.Config{PrevQueueSize: 1, NextQueueSize: 1})
	current.Queue.SetCurrent(&queue.Song{
		Title:    "Now",
		Path:     "songs/now.mp3",
		Duration: 30 * time.Second,
	})
	current.Playhead.Rewind(30 * time.Second)
	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)

	first := getPlaying(t, router, stationID)
	if !first.Playing {
		t.Fatal("station should be on air without listeners")
	}
	if first.Current == nil || first.Current.Path != "songs/now.mp3" {
		t.Fatalf("path = %+v", first.Current)
	}
	if first.Position == nil || *first.Position != 0 {
		t.Fatalf("position = %v, want 0", first.Position)
	}
	if first.SongEpoch == 0 {
		t.Fatal("song_epoch = 0, want Rewind generation")
	}
	if first.StartedAt == nil {
		t.Fatal("started_at missing")
	}
	firstEpoch := first.SongEpoch
	firstStarted := *first.StartedAt

	clock.Advance(3 * time.Second)
	second := getPlaying(t, router, stationID)
	if second.Position == nil || *second.Position != 0 {
		t.Fatalf("position = %v, want 0 before any audio is published", second.Position)
	}

	current.Playhead.Advance(3 * time.Second)
	third := getPlaying(t, router, stationID)
	if third.Position == nil || *third.Position != 3000 {
		t.Fatalf("position = %v, want 3000 after published 3s", third.Position)
	}
	if third.Remaining == nil || *third.Remaining != 27000 {
		t.Fatalf("remaining_ms = %v, want 27000", ptrMS(third.Remaining))
	}
	if third.SongEpoch != firstEpoch {
		t.Fatalf("song_epoch changed mid-track: %d -> %d", firstEpoch, third.SongEpoch)
	}
	if third.StartedAt == nil || !third.StartedAt.Equal(firstStarted) {
		t.Fatalf("started_at drifted mid-track: %v -> %v", firstStarted, third.StartedAt)
	}
}

// TestServePlayingPositionInterpolatesDuringWirePace ramps /playing position
// between publish boundaries instead of landing only on whole-second steps.
func TestServePlayingPositionInterpolatesDuringWirePace(t *testing.T) {
	store := station.NewStore()
	const stationID = "playing-ramp-station"
	t.Cleanup(func() { store.Remove(stationID) })

	clock := &playingClock{now: time.Unix(0, 0)}
	current := station.NewStationBuilderWithID(stationID).
		WithPlayheadConfig(player.Config{PauseAfter: -1, Clock: clock}).
		Build()
	current.Queue = queue.New(queue.Config{PrevQueueSize: 1, NextQueueSize: 1})
	current.Queue.SetCurrent(&queue.Song{
		Title:    "Now",
		Path:     "songs/now.mp3",
		Duration: 30 * time.Second,
	})
	current.Playhead.Rewind(30 * time.Second)
	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)

	current.Playhead.AdvancePublished(time.Second, time.Second)
	mid := getPlaying(t, router, stationID)
	if mid.Position == nil || *mid.Position != 0 {
		t.Fatalf("position at publish start = %v, want 0", mid.Position)
	}

	clock.Advance(500 * time.Millisecond)
	ramp := getPlaying(t, router, stationID)
	if ramp.Position == nil || *ramp.Position != 500 {
		t.Fatalf("position mid-ramp = %v, want 500", ramp.Position)
	}
	if ramp.Remaining == nil || *ramp.Remaining != 29500 {
		t.Fatalf("remaining_ms = %v, want 29500", ptrMS(ramp.Remaining))
	}
}

// getPlaying issues GET /playing and decodes the JSON snapshot.
func getPlaying(t *testing.T, router chi.Router, stationID string) stationhttp.PlayingResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/stations/"+stationID+"/playing", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var got stationhttp.PlayingResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return got
}

// ptrMS returns *v, or -1 when v is nil, for assertion messages.
func ptrMS(v *int64) int64 {
	if v == nil {
		return -1
	}
	return *v
}
