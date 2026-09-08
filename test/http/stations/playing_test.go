package stations_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/http/stations"
	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

func TestServePlayingUsesTrimmedDurationAndQueues(t *testing.T) {
	store := station.NewStore()
	const stationID = "playing-test-station"
	t.Cleanup(func() { store.Remove(stationID) })

	current := station.NewStationBuilderWithID(stationID).
		WithPlayheadConfig(player.Config{PauseAfter: 0}).
		Build()
	fallback := &ffmpeg.Artwork{MimeType: "image/jpeg", Width: 512, Height: 512}
	current.Queue = queue.New(queue.Config{
		PrevQueueSize: 2,
		NextQueueSize: 2,
		Artwork:       fallback,
	})
	current.Queue.SetCurrent(&queue.Song{
		Title:    "Now",
		Artist:   "Lithu",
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
	current.Playhead.Rewind(current.Queue.CurrentSong.PlayableDuration())
	current.Playhead.Seek(10 * time.Second)
	current.Playhead.AddListener()
	t.Cleanup(current.Playhead.RemoveListener)

	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stations.New(store, nil).RegisterRoutes(router)

	req := httptest.NewRequest(http.MethodGet, "/stations/"+stationID+"/playing", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var got stations.PlayingResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.StationID != stationID {
		t.Fatalf("station_id = %q", got.StationID)
	}
	if got.Listeners != 1 {
		t.Fatalf("listeners = %d, want 1", got.Listeners)
	}
	if got.Current == nil || got.Current.Title != "Now" {
		t.Fatalf("current = %+v", got.Current)
	}
	if got.Current.Duration.TotalMS != 99000 {
		t.Fatalf("duration.total_ms = %d, want 99000 (audible length, not 120s file)", got.Current.Duration.TotalMS)
	}
	if got.Current.Duration.PositionMS == nil || *got.Current.Duration.PositionMS != 10000 {
		t.Fatalf("duration.position_ms = %v, want 10000", got.Current.Duration.PositionMS)
	}
	if got.Current.Duration.RemainingMS == nil || *got.Current.Duration.RemainingMS != 89000 {
		t.Fatalf("duration.remaining_ms = %d, want 89000", ptrMS(got.Current.Duration.RemainingMS))
	}
	if got.Current.Artwork == nil || got.Current.Artwork.MimeType != "image/jpeg" ||
		got.Current.Artwork.Width != 512 || got.Current.Artwork.Height != 512 {
		t.Fatalf("current artwork = %+v, want station fallback", got.Current.Artwork)
	}
	if len(got.Queue.Next) != 1 || got.Queue.Next[0].Title != "Later" {
		t.Fatalf("next = %+v", got.Queue.Next)
	}
	if got.Queue.Next[0].Duration.TotalMS != 60000 {
		t.Fatalf("next duration.total_ms = %d, want 60000", got.Queue.Next[0].Duration.TotalMS)
	}
	if got.Queue.Next[0].Duration.PositionMS != nil || got.Queue.Next[0].Duration.RemainingMS != nil {
		t.Fatalf("queued tracks must not include playhead fields: %+v", got.Queue.Next[0].Duration)
	}
	if got.Queue.Next[0].Artwork == nil || got.Queue.Next[0].Artwork.MimeType != "image/jpeg" {
		t.Fatalf("next artwork = %+v, want station fallback", got.Queue.Next[0].Artwork)
	}
	if len(got.Queue.Previous) != 1 || got.Queue.Previous[0].Title != "Earlier" {
		t.Fatalf("previous = %+v", got.Queue.Previous)
	}
}

func TestServePlayingUnknownStation(t *testing.T) {
	router := chi.NewRouter()
	stations.New(station.NewStore(), nil).RegisterRoutes(router)

	req := httptest.NewRequest(http.MethodGet, "/stations/missing/playing", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func ptrMS(v *int64) int64 {
	if v == nil {
		return -1
	}
	return *v
}
