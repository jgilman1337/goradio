package public_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	publicassets "github.com/jgilman1337/goradio/public"
)

// TestProductionFileSystemPrefersDisk verifies a rebuilt dist is served without recompiling Go.
func TestProductionFileSystemPrefersDisk(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	distDir := filepath.Join(dir, "dist")
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		t.Fatalf("mkdir dist: %v", err)
	}
	marker := []byte("disk-marker\n")
	if err := os.WriteFile(filepath.Join(distDir, "marker.txt"), marker, 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	original := publicassets.DefaultDistDir
	publicassets.DefaultDistDir = filepath.Join(dir, "dist")
	t.Cleanup(func() {
		publicassets.DefaultDistDir = original
	})

	request := httptest.NewRequest(http.MethodGet, "/static/marker.txt", nil)
	response := httptest.NewRecorder()
	file, err := publicassets.ProductionFileSystem().Open("/marker.txt")
	if err != nil {
		t.Fatalf("open marker: %v", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		t.Fatalf("stat marker: %v", err)
	}
	http.ServeContent(response, request, "marker.txt", info.ModTime(), file)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if body := response.Body.String(); body != string(marker) {
		t.Fatalf("body = %q, want %q", body, string(marker))
	}
}