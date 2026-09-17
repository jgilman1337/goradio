package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestCORSAllowsMetadataPreflight verifies file-backed demos can preflight
// the ICY metadata header before opening an audio stream.
func TestCORSAllowsMetadataPreflight(t *testing.T) {
	handlerCalled := false
	handler := CORS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusTeapot)
	}))
	request := httptest.NewRequest(http.MethodOptions, "/stations/lithu/listen", nil)
	request.Header.Set("Origin", "null")
	request.Header.Set("Access-Control-Request-Method", http.MethodGet)
	request.Header.Set("Access-Control-Request-Headers", "icy-metadata")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("preflight status = %d, want %d", response.Code, http.StatusOK)
	}
	if handlerCalled {
		t.Fatal("preflight reached the stream handler")
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("allow origin = %q, want %q", got, "*")
	}
	if got := response.Header().Get("Access-Control-Allow-Methods"); got != http.MethodGet {
		t.Fatalf("allow methods = %q, want %q", got, http.MethodGet)
	}
	if got := response.Header().Get("Access-Control-Allow-Headers"); got != "Icy-Metadata" {
		t.Fatalf("allow headers = %q, want %q", got, "Icy-Metadata")
	}
}
