package stations_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/http/stations"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/station"
)

// TestServeListHTMLServesTheStationPage verifies a browser navigation receives
// the station list document.
func TestServeListHTMLServesTheStationPage(t *testing.T) {
	router := chi.NewRouter()
	stationhttp.New(station.NewStore(), nil).RegisterRoutes(router)

	request := httptest.NewRequest(http.MethodGet, stations.ListPath, nil)
	request.Header.Set("Accept", "text/html,application/xhtml+xml")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if !strings.Contains(response.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("content type = %q, want text/html", response.Header().Get("Content-Type"))
	}
	if !strings.Contains(response.Body.String(), `id="app"`) {
		t.Fatalf("body missing station page mount point: %s", response.Body.String())
	}
}

// TestServeListJSONOmitsUnlistedStations verifies the JSON listing keeps
// loaded stations and drops unlisted ones.
func TestServeListJSONOmitsUnlistedStations(t *testing.T) {
	store := station.NewStore()
	listed := addListFixture(t, store, "listed-radio", false)
	unlisted := addListFixture(t, store, "hidden-radio", true)
	t.Cleanup(func() {
		store.Remove(listed.ID)
		store.Remove(unlisted.ID)
		listed.Stop()
		unlisted.Stop()
	})

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)

	request := httptest.NewRequest(http.MethodGet, stations.ListPath, nil)
	request.Header.Set("Accept", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	var body stations.ListResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if _, ok := body.Stations["listed-radio"]; !ok {
		t.Fatal("listed station missing from JSON list")
	}
	if _, ok := body.Stations["hidden-radio"]; ok {
		t.Fatal("unlisted station included in JSON list")
	}
}

// addListFixture stores one manifest-backed station for the list tests.
func addListFixture(t *testing.T, store *station.Store, id string, unlisted bool) *station.Station {
	t.Helper()

	current := station.NewStationBuilderWithID(id).
		WithManifest(&station.Manifest{
			ID:          id,
			DisplayName: id,
			Unlisted:    unlisted,
		}).
		Build()
	if !store.Add(current) {
		t.Fatalf("failed to add %s", id)
	}
	return current
}
