package stations_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/http/stations"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/station"
)

// TestReconcileStationsUpdatesPublicList shows added, edited, unlisted, and
// deleted manifests on the station list and info routes.
func TestReconcileStationsUpdatesPublicList(t *testing.T) {
	root := t.TempDir()
	manifestPath := filepath.Join(root, "live", "live.goradio.yml")
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
		t.Fatalf("create station directory: %v", err)
	}
	body := []byte(`id: reconcile-http
display_name: On Air
root_data_dir: .
artwork: {}
audio_stream: {}
`)
	if err := os.WriteFile(manifestPath, body, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	t.Cleanup(func() {
		loaded, ok := station.NewStore().Get("reconcile-http")
		if !ok {
			return
		}
		station.NewStore().Remove("reconcile-http")
		loaded.Stop()
	})

	station.ReconcileStations(root)
	router := chi.NewRouter()
	stationhttp.New(station.NewStore(), nil).RegisterRoutes(router)

	list := getJSON[stations.ListResponse](t, router, stations.ListPath+"/")
	got, ok := list.Stations["reconcile-http"]
	if !ok {
		t.Fatal("new station missing from JSON list")
	}
	if got.DisplayName != "On Air" {
		t.Fatalf("list display name = %q, want On Air", got.DisplayName)
	}
	info := getJSON[stationhttp.InfoResponse](t, router, "/stations/reconcile-http/info")
	if info.Manifest == nil || info.Manifest.DisplayName != "On Air" {
		t.Fatalf("info display name = %+v, want On Air", info.Manifest)
	}

	edited := []byte(`id: reconcile-http
display_name: Hidden
unlisted: true
root_data_dir: .
artwork: {}
audio_stream: {}
`)
	if err := os.WriteFile(manifestPath, edited, 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(root)
	list = getJSON[stations.ListResponse](t, router, stations.ListPath+"/")
	if _, ok := list.Stations["reconcile-http"]; ok {
		t.Fatal("unlisted station stayed in the JSON list")
	}
	info = getJSON[stationhttp.InfoResponse](t, router, "/stations/reconcile-http/info")
	if info.Manifest == nil || info.Manifest.DisplayName != "Hidden" {
		t.Fatalf("info display name = %+v, want Hidden", info.Manifest)
	}

	if err := os.Remove(manifestPath); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}
	station.ReconcileStations(root)
	request := httptest.NewRequest(http.MethodGet, "/stations/reconcile-http/info", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.Code)
	}
	list = getJSON[stations.ListResponse](t, router, stations.ListPath+"/")
	if _, ok := list.Stations["reconcile-http"]; ok {
		t.Fatal("deleted station stayed in the JSON list")
	}
}

// TestReconcileStationsListsStationAgainWhenListed puts a station back on the
// public list after unlisted is cleared.
func TestReconcileStationsListsStationAgainWhenListed(t *testing.T) {
	root := t.TempDir()
	manifestPath := filepath.Join(root, "live", "live.goradio.yml")
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
		t.Fatalf("create station directory: %v", err)
	}
	hidden := []byte(`id: reconcile-http-listed
display_name: Hidden
unlisted: true
root_data_dir: .
artwork: {}
audio_stream: {}
`)
	if err := os.WriteFile(manifestPath, hidden, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	t.Cleanup(func() {
		loaded, ok := station.NewStore().Get("reconcile-http-listed")
		if !ok {
			return
		}
		station.NewStore().Remove("reconcile-http-listed")
		loaded.Stop()
	})
	station.ReconcileStations(root)

	router := chi.NewRouter()
	stationhttp.New(station.NewStore(), nil).RegisterRoutes(router)
	list := getJSON[stations.ListResponse](t, router, stations.ListPath+"/")
	if _, ok := list.Stations["reconcile-http-listed"]; ok {
		t.Fatal("unlisted station was included in the JSON list")
	}

	shown := []byte(`id: reconcile-http-listed
display_name: Shown
unlisted: false
root_data_dir: .
artwork: {}
audio_stream: {}
`)
	if err := os.WriteFile(manifestPath, shown, 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(root)
	list = getJSON[stations.ListResponse](t, router, stations.ListPath+"/")
	got, ok := list.Stations["reconcile-http-listed"]
	if !ok {
		t.Fatal("listed station missing from JSON list")
	}
	if got.DisplayName != "Shown" {
		t.Fatalf("list display name = %q, want Shown", got.DisplayName)
	}
}

// getJSON performs GET path and decodes a JSON object response.
func getJSON[T any](t *testing.T, router http.Handler, path string) T {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("Accept", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200: %s", path, response.Code, response.Body.String())
	}
	var decoded T
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return decoded
}
