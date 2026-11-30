package pages_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/http/pages"
)

// TestServeHomeServesTheAboutPage verifies the site root returns the about document.
func TestServeHomeServesTheAboutPage(t *testing.T) {
	router := chi.NewRouter()
	pages.RegisterRoutes(router)

	request := httptest.NewRequest(http.MethodGet, pages.HomePath, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if !strings.Contains(response.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("content type = %q, want text/html", response.Header().Get("Content-Type"))
	}
	if !strings.Contains(response.Body.String(), `id="app"`) {
		t.Fatalf("body missing about page mount point: %s", response.Body.String())
	}
}
