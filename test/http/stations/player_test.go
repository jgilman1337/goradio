package stations_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/station"
)

// TestServeStationPlayerServesTheCompleteSite verifies root and nested site files
// are available below the station player directory.
func TestServeStationPlayerServesTheCompleteSite(t *testing.T) {
	const stationID = "player-site-test"
	root := t.TempDir()
	writeTestFile(t, root, "index.html", "<html>player</html>")
	writeTestFile(t, root, "footer.json", `{"message":"hello"}`)
	writeTestFile(t, root, "assets/index.js", "console.log('player');")

	store := station.NewStore()
	current := station.NewStationBuilderWithID(stationID).
		WithManifest(&station.Manifest{
			ID: stationID,
			PlayerUi: &station.PlayerUi{
				RootDir:   root,
				IndexName: "index.html",
			},
		}).
		Build()
	if !store.Add(current) {
		t.Fatal("failed to add test station")
	}
	t.Cleanup(func() {
		store.Remove(stationID)
		current.Stop()
	})

	handler := stationhttp.New(store, nil)
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	t.Run("redirects entrypoint to trailing slash", func(t *testing.T) {
		response := serveRequest(router, http.MethodGet, "/stations/"+stationID+"/player")
		if response.Code != http.StatusPermanentRedirect {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusPermanentRedirect)
		}
		if location := response.Header().Get("Location"); location != "/stations/"+stationID+"/player/" {
			t.Fatalf("location = %q, want trailing slash", location)
		}
	})
	t.Run("serves entrypoint", func(t *testing.T) {
		response := serveRequest(router, http.MethodGet, "/stations/"+stationID+"/player/")
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, location = %q", response.Code, response.Header().Get("Location"))
		}
		assertBody(t, response, http.StatusOK, "<html>player</html>")
	})
	t.Run("serves the site shell for a top-level visit", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/stations/"+stationID+"/player/", nil)
		request.Header.Set("Sec-Fetch-Dest", "document")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", response.Code)
		}
		if !strings.Contains(response.Body.String(), `id="app"`) {
			t.Fatalf("body missing site shell: %s", response.Body.String())
		}
	})
	t.Run("serves the player document when the shell asks for it", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/stations/"+stationID+"/player/?player=document", nil)
		request.Header.Set("Sec-Fetch-Dest", "document")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		assertBody(t, response, http.StatusOK, "<html>player</html>")
	})
	t.Run("serves root files", func(t *testing.T) {
		response := serveRequest(router, http.MethodGet, "/stations/"+stationID+"/player/footer.json")
		assertBody(t, response, http.StatusOK, `{"message":"hello"}`)
	})
	t.Run("serves nested files", func(t *testing.T) {
		response := serveRequest(router, http.MethodGet, "/stations/"+stationID+"/player/assets/index.js")
		assertBody(t, response, http.StatusOK, "console.log('player');")
	})
	t.Run("rejects legacy asset prefixes", func(t *testing.T) {
		response := serveRequest(router, http.MethodGet, "/stations/"+stationID+"/static/footer.json")
		if response.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
		}
	})
	t.Run("does not list directories", func(t *testing.T) {
		response := serveRequest(router, http.MethodGet, "/stations/"+stationID+"/player/assets/")
		if response.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
		}
	})
	t.Run("keeps station API routes separate", func(t *testing.T) {
		response := serveRequest(router, http.MethodGet, "/stations/"+stationID+"/info")
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
		}
	})
}

// TestServeStationPlayerSupportsStylesheetOnlySites verifies a station can
// theme the embedded player without supplying a custom HTML entrypoint.
func TestServeStationPlayerSupportsStylesheetOnlySites(t *testing.T) {
	const stationID = "player-css-test"
	root := t.TempDir()
	writeTestFile(t, root, "theme.css", ":root { --player-accent: red; }")

	store := station.NewStore()
	current := station.NewStationBuilderWithID(stationID).
		WithManifest(&station.Manifest{
			ID: stationID,
			PlayerUi: &station.PlayerUi{
				RootDir:    root,
				Stylesheet: "theme.css",
			},
		}).
		Build()
	if !store.Add(current) {
		t.Fatal("failed to add test station")
	}
	t.Cleanup(func() {
		store.Remove(stationID)
		current.Stop()
	})

	handler := stationhttp.New(store, nil)
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	t.Run("serves the embedded player with the stylesheet link", func(t *testing.T) {
		response := serveRequest(router, http.MethodGet, "/stations/"+stationID+"/player/")
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
		}
		if !strings.Contains(
			response.Body.String(),
			`<link rel="stylesheet" href="./theme.css">`,
		) {
			t.Fatalf("response does not link the configured stylesheet: %q", response.Body.String())
		}
	})
	t.Run("serves the stylesheet", func(t *testing.T) {
		response := serveRequest(router, http.MethodGet, "/stations/"+stationID+"/player/theme.css")
		assertBody(t, response, http.StatusOK, ":root { --player-accent: red; }")
	})
}

// writeTestFile creates a file below root for station site route tests.
func writeTestFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create parent directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}
}

// serveRequest executes one request against the station router.
func serveRequest(router http.Handler, method, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

// assertBody checks an HTTP status and exact response body.
func assertBody(t *testing.T, response *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d; body = %q", response.Code, status, response.Body.String())
	}
	if strings.TrimSpace(response.Body.String()) != body {
		t.Fatalf("body = %q, want %q", response.Body.String(), body)
	}
}
