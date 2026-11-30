package stations_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/station"
)

// TestServeVoteSkipAdvancesAtThreshold skips when the only listener votes.
func TestServeVoteSkipAdvancesAtThreshold(t *testing.T) {
	store := station.NewStore()
	const stationID = "vote-skip-http"
	t.Cleanup(func() { store.Remove(stationID) })

	current := newPlayingTestStation(t, stationID)
	current.Queue.SetSkipLibraryRefill(true)
	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)

	body := bytes.NewBufferString(`{"voter":"listener-1"}`)
	req := httptest.NewRequest(http.MethodPost, "/stations/"+stationID+"/voteskip", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var response struct {
		stationhttp.PlayingResponse
		Voted   bool `json:"voted"`
		Skipped bool `json:"skipped"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.Voted || !response.Skipped {
		t.Fatalf("response = %+v", response)
	}
	if response.Current == nil || response.Current.Title != "Later" {
		t.Fatalf("current = %+v", response.Current)
	}
}
