package pages_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/http/pages"
)

// TestServeServiceWorkerServesTheSiteWorker verifies the installable app can
// register a root-scoped worker.
func TestServeServiceWorkerServesTheSiteWorker(t *testing.T) {
	router := chi.NewRouter()
	pages.RegisterRoutes(router)

	request := httptest.NewRequest(http.MethodGet, pages.ServiceWorkerPath, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if !strings.Contains(response.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("content type = %q, want javascript", response.Header().Get("Content-Type"))
	}
	if response.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("cache control = %q, want no-cache", response.Header().Get("Cache-Control"))
	}
	if !strings.Contains(response.Body.String(), "goradio-shell") {
		t.Fatalf("worker missing shell cache name: %s", response.Body.String())
	}
}

// TestServeWebManifestServesTheInstallableApp verifies the shell manifest is
// available at the site root.
func TestServeWebManifestServesTheInstallableApp(t *testing.T) {
	router := chi.NewRouter()
	pages.RegisterRoutes(router)

	request := httptest.NewRequest(http.MethodGet, pages.ManifestPath, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if !strings.Contains(response.Header().Get("Content-Type"), "application/manifest+json") {
		t.Fatalf("content type = %q, want application/manifest+json", response.Header().Get("Content-Type"))
	}
	if !strings.Contains(response.Body.String(), `"start_url": "/"`) {
		t.Fatalf("manifest missing start_url: %s", response.Body.String())
	}
}
