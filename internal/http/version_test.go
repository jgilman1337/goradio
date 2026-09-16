package http

import (
	"encoding/json"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"

	goradio "github.com/jgilman1337/goradio"
)

// TestServeVersionReturnsAuthoritativeVersion verifies GET /version matches
// goradio.Version.
func TestServeVersionReturnsAuthoritativeVersion(t *testing.T) {
	request := httptest.NewRequest(stdhttp.MethodGet, VersionPath, nil)
	response := httptest.NewRecorder()

	ServeVersion(response, request)

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, stdhttp.StatusOK)
	}
	var body VersionResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode version body: %v", err)
	}
	if body.Version != goradio.Version {
		t.Fatalf("version = %q, want %q", body.Version, goradio.Version)
	}
	if body.Version == "" {
		t.Fatal("version is empty")
	}
}
