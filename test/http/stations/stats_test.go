package stations_test

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// TestIcecastStatusEndpoints checks 7.html, status-json.xsl, /stats, and /nextsongs.
func TestIcecastStatusEndpoints(t *testing.T) {
	store := station.NewStore()
	const stationID = "icecast-stats-station"
	t.Cleanup(func() { store.Remove(stationID) })

	current := station.NewStationBuilderWithID(stationID).
		WithPlayheadConfig(player.Config{PauseAfter: -1}).
		Build()
	current.Manifest = &station.Manifest{
		ID:          stationID,
		DisplayName: "Lithuanian Radio",
		Description: "Lithuanian Radio is a radio station that plays Lithuanian music.",
		Genre:       "world",
		AudioStream: &station.AudioStream{
			Format:     atypes.FormatOPUS,
			Bitrate:    atypes.Bitrate192,
			SampleRate: atypes.SampleRate48000,
		},
	}
	current.Queue = queue.New(queue.Config{PrevQueueSize: 1, NextQueueSize: 2})
	current.Queue.SetCurrent(&queue.Song{Title: "O, Meile", Artist: "Linksmučiai", Duration: time.Minute})
	if err := current.Queue.EnqueueNext(&queue.Song{Title: "Later", Artist: "Band", Duration: time.Minute}); err != nil {
		t.Fatalf("enqueue next: %v", err)
	}
	current.Playhead.Rewind(time.Minute)
	current.Stream = stream.NewHTTPStream(stream.HTTPConfig{BitrateKbps: 192, Format: atypes.FormatOPUS})
	t.Cleanup(current.Stream.Close)

	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)

	t.Run("7.html", func(t *testing.T) {
		rec := serve(t, router, "/stations/"+stationID+"/7.html")
		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, body)
		}
		if !strings.Contains(body, "<body>") || !strings.Contains(body, "</body>") {
			t.Fatalf("7.html missing body tags: %s", body)
		}
		if !strings.Contains(body, "Linksmučiai - O") || !strings.Contains(body, "Meile") {
			t.Fatalf("7.html missing song title: %s", body)
		}
	})

	t.Run("status-json.xsl", func(t *testing.T) {
		rec := serve(t, router, "/stations/"+stationID+"/status-json.xsl")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload struct {
			IceStats struct {
				ServerID string `json:"server_id"`
				Source   struct {
					Title     string `json:"title"`
					Artist    string `json:"artist"`
					Bitrate   int    `json:"bitrate"`
					Listeners int    `json:"listeners"`
					ListenURL string `json:"listenurl"`
				} `json:"source"`
			} `json:"icestats"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if payload.IceStats.Source.Title != "Linksmučiai - O, Meile" {
			t.Fatalf("title = %q", payload.IceStats.Source.Title)
		}
		if payload.IceStats.Source.Bitrate != 192 {
			t.Fatalf("bitrate = %d", payload.IceStats.Source.Bitrate)
		}
		if !strings.HasSuffix(payload.IceStats.Source.ListenURL, "/stations/"+stationID+"/listen") {
			t.Fatalf("listenurl = %q", payload.IceStats.Source.ListenURL)
		}
	})

	t.Run("stats", func(t *testing.T) {
		rec := serve(t, router, "/stations/"+stationID+"/stats")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var doc struct {
			StreamStats struct {
				SongTitle    string `xml:"SONGTITLE"`
				Bitrate      int    `xml:"BITRATE"`
				StreamStatus int    `xml:"STREAMSTATUS"`
				NextTitle    string `xml:"NEXTTITLE"`
			} `xml:"STREAMSTATS"`
		}
		if err := xml.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("decode: %v\n%s", err, rec.Body.String())
		}
		if doc.StreamStats.SongTitle != "Linksmučiai - O, Meile" {
			t.Fatalf("SONGTITLE = %q", doc.StreamStats.SongTitle)
		}
		if doc.StreamStats.NextTitle != "Band - Later" {
			t.Fatalf("NEXTTITLE = %q", doc.StreamStats.NextTitle)
		}
		if doc.StreamStats.Bitrate != 192 || doc.StreamStats.StreamStatus != 1 {
			t.Fatalf("stats = %+v", doc.StreamStats)
		}
	})

	t.Run("nextsongs", func(t *testing.T) {
		rec := serve(t, router, "/stations/"+stationID+"/nextsongs")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var doc struct {
			NextSongs struct {
				Songs []string `xml:"SONG"`
			} `xml:"NEXTSONGS"`
		}
		if err := xml.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("decode: %v\n%s", err, rec.Body.String())
		}
		if len(doc.NextSongs.Songs) != 1 || doc.NextSongs.Songs[0] != "Band - Later" {
			t.Fatalf("nextsongs = %#v", doc.NextSongs.Songs)
		}
	})
}

// serve issues GET path against router and returns the recorder.
func serve(t *testing.T, router http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	_, _ = io.Copy(io.Discard, rec.Result().Body)
	return rec
}
