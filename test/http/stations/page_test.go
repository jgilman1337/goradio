package stations_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/station"
)

// TestServePageServesTheStationDocument verifies a known station returns the
// public station page, including with a trailing slash.
func TestServePageServesTheStationDocument(t *testing.T) {
	const stationID = "page-radio"
	store := station.NewStore()
	current := station.NewStationBuilderWithID(stationID).
		WithManifest(&station.Manifest{
			ID:          stationID,
			DisplayName: "Page Radio",
			Unlisted:    true,
		}).
		Build()
	if !store.Add(current) {
		t.Fatal("failed to add test station")
	}
	t.Cleanup(func() {
		store.Remove(stationID)
		current.Stop()
	})

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)

	for _, path := range []string{"/stations/" + stationID, "/stations/" + stationID + "/"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Accept", "text/html")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		if response.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, response.Code)
		}
		if !strings.Contains(response.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s content type = %q, want text/html", path, response.Header().Get("Content-Type"))
		}
		if !strings.Contains(response.Body.String(), `id="app"`) {
			t.Fatalf("%s body missing station page mount point: %s", path, response.Body.String())
		}
	}
}

// TestServePageNotFound verifies an unknown station does not receive the page.
func TestServePageNotFound(t *testing.T) {
	router := chi.NewRouter()
	stationhttp.New(station.NewStore(), nil).RegisterRoutes(router)

	request := httptest.NewRequest(http.MethodGet, "/stations/missing-radio", nil)
	request.Header.Set("Accept", "text/html")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.Code)
	}
}

// TestServePageLeavesInfoJSON verifies the station page does not replace the
// manifest endpoint.
func TestServePageLeavesInfoJSON(t *testing.T) {
	const stationID = "page-info-radio"
	store := station.NewStore()
	current := station.NewStationBuilderWithID(stationID).
		WithManifest(&station.Manifest{
			ID:          stationID,
			DisplayName: "Page Info Radio",
		}).
		Build()
	if !store.Add(current) {
		t.Fatal("failed to add test station")
	}
	t.Cleanup(func() {
		store.Remove(stationID)
		current.Stop()
	})

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)

	request := httptest.NewRequest(http.MethodGet, "/stations/"+stationID+"/info", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if !strings.Contains(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("content type = %q, want application/json", response.Header().Get("Content-Type"))
	}
}
