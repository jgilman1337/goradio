package stations_test

import (
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/internal/station"
)

// TestServeDownloadSongServesLibraryFileAsAttachment writes the current song
// with Content-Disposition: attachment so browsers save it instead of playing.
func TestServeDownloadSongServesLibraryFileAsAttachment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "now.mp3")
	payload := []byte("fake-mp3-bytes")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("write song: %v", err)
	}

	router, stationID := downloadRouter(t, &queue.Song{
		Title:    "Now",
		Path:     path,
		Filename: "now.mp3",
	})

	rec := serve(t, router, "/stations/"+stationID+"/download")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.Bytes(); string(got) != string(payload) {
		t.Fatalf("body = %q, want %q", got, payload)
	}

	media, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
	if err != nil {
		t.Fatalf("Content-Disposition: %v", err)
	}
	if media != "attachment" {
		t.Fatalf("disposition type = %q, want attachment", media)
	}
	if params["filename"] != "now.mp3" {
		t.Fatalf("filename = %q, want now.mp3", params["filename"])
	}
}

// TestServeDownloadSongMissingStatesReturns404 covers unknown stations, a
// missing queue, no current song, and a queued path that is not a file.
func TestServeDownloadSongMissingStatesReturns404(t *testing.T) {
	t.Run("unknown station", func(t *testing.T) {
		router := chi.NewRouter()
		stationhttp.New(station.NewStore(), nil).RegisterRoutes(router)
		rec := serve(t, router, "/stations/missing/download")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("no queue", func(t *testing.T) {
		store := station.NewStore()
		const stationID = "download-no-queue"
		t.Cleanup(func() { store.Remove(stationID) })
		current := station.NewStationBuilderWithID(stationID).
			WithPlayheadConfig(player.Config{PauseAfter: 0}).
			Build()
		current.Manifest = &station.Manifest{ID: stationID}
		if !store.Add(current) {
			t.Fatal("store rejected test station")
		}
		router := chi.NewRouter()
		stationhttp.New(store, nil).RegisterRoutes(router)
		rec := serve(t, router, "/stations/"+stationID+"/download")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("no current song", func(t *testing.T) {
		router, stationID := downloadRouter(t, nil)
		rec := serve(t, router, "/stations/"+stationID+"/download")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("empty path", func(t *testing.T) {
		router, stationID := downloadRouter(t, &queue.Song{Title: "Now"})
		rec := serve(t, router, "/stations/"+stationID+"/download")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		router, stationID := downloadRouter(t, &queue.Song{
			Path:     filepath.Join(t.TempDir(), "gone.mp3"),
			Filename: "gone.mp3",
		})
		rec := serve(t, router, "/stations/"+stationID+"/download")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("directory", func(t *testing.T) {
		dir := t.TempDir()
		router, stationID := downloadRouter(t, &queue.Song{
			Path:     dir,
			Filename: "album",
		})
		rec := serve(t, router, "/stations/"+stationID+"/download")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})
}

// downloadRouter registers /stations routes for a station whose current song
// is song. A nil song leaves the queue empty.
func downloadRouter(t *testing.T, song *queue.Song) (http.Handler, string) {
	t.Helper()
	store := station.NewStore()
	stationID := "download-" + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, t.Name())
	t.Cleanup(func() { store.Remove(stationID) })

	current := station.NewStationBuilderWithID(stationID).
		WithPlayheadConfig(player.Config{PauseAfter: 0}).
		Build()
	current.Manifest = &station.Manifest{ID: stationID}
	current.Queue = queue.New(queue.Config{PrevQueueSize: 1, NextQueueSize: 1})
	if song != nil {
		current.Queue.SetCurrent(song)
	}
	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)
	return router, stationID
}
