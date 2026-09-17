package station

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/http/middleware"
	publicassets "github.com/jgilman1337/goradio/public"
)

const (
	// PlayerPath is the URL for the embedded player UI.
	PlayerPath = "/player"

	// stationPlayerPath is the URL for a station's player entrypoint.
	stationPlayerPath = "/{id}/player"

	// stationPlayerStaticPath is the URL prefix for station UI assets.
	stationPlayerStaticPath = "/{id}/static/*"

	// stationPlayerAssetsPath is the URL prefix emitted by station-local Vite builds.
	stationPlayerAssetsPath = "/{id}/assets/*"
)

// ServePlayer serves the embedded global player page.
func ServePlayer(writer http.ResponseWriter, request *http.Request) {
	// Open the embedded production build.
	embeddedRoot, err := fs.Sub(publicassets.EmbeddedAssets, "dist")
	if err != nil {
		http.NotFound(writer, request)
		return
	}

	// Serve the embedded player entrypoint.
	servePlayerFile(writer, request, http.FS(embeddedRoot), "pages/station/player/index.html")
}

// ServeStationPlayer serves a station's configured player entrypoint.
func (h *Handler) ServeStationPlayer(writer http.ResponseWriter, request *http.Request) {
	// Resolve the station referenced by the URL.
	current, ok := h.store.Get(chi.URLParam(request, "id"))
	if !ok || current.Manifest == nil {
		http.NotFound(writer, request)
		return
	}
	if current.Manifest.PlayerUi == nil {
		ServePlayer(writer, request)
		return
	}

	// Use the configured entrypoint within the station UI root.
	indexName := current.Manifest.PlayerUi.IndexName
	if !validRelativePath(indexName) {
		http.NotFound(writer, request)
		return
	}
	// Fall back to the embedded player when the configured custom entrypoint
	// has not been built or is otherwise unavailable.
	if _, err := os.Stat(filepath.Join(current.Manifest.PlayerUi.RootDir, indexName)); err != nil {
		// Warn when the configured station UI cannot be served.
		h.logger.Warn(
			"station player UI unavailable; using embedded player",
			"station_id", current.Manifest.ID,
			"root_dir", current.Manifest.PlayerUi.RootDir,
			"index_name", indexName,
			"error", err,
		)
		ServePlayer(writer, request)
		return
	}
	servePlayerFile(writer, request, http.Dir(current.Manifest.PlayerUi.RootDir), indexName)
}

// ServeStationPlayerStatic serves files from a station's configured UI root.
func (h *Handler) ServeStationPlayerStatic(writer http.ResponseWriter, request *http.Request) {
	// Resolve the station referenced by the URL.
	current, ok := h.store.Get(chi.URLParam(request, "id"))
	if !ok || current.Manifest == nil || current.Manifest.PlayerUi == nil {
		http.NotFound(writer, request)
		return
	}

	// Strip the route prefix before handing the request to the shared static handler.
	requestPath := strings.TrimPrefix(request.URL.Path, "/stations/")
	parts := strings.SplitN(requestPath, "/", 3)
	if len(parts) != 3 {
		http.NotFound(writer, request)
		return
	}

	// Remove the legacy static URL segment while preserving assets subdirectories.
	relativePath := parts[2]
	if parts[1] != "static" {
		relativePath = parts[1] + "/" + parts[2]
	}
	if !validRelativePath(relativePath) {
		http.NotFound(writer, request)
		return
	}
	static := h.static
	// Keep manually constructed handlers safe by lazily restoring the shared handler.
	if static == nil {
		static = middleware.NewStaticHandler(h.logger)
	}
	static.ServeFileSystem(
		writer,
		request,
		relativePath,
		http.Dir(current.Manifest.PlayerUi.RootDir),
	)
}

// servePlayerFile serves one UI file without FileServer's index redirects.
func servePlayerFile(
	writer http.ResponseWriter,
	request *http.Request,
	files http.FileSystem,
	path string,
) {
	// Open the requested file through the configured filesystem.
	file, err := files.Open("/" + path)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	defer file.Close()

	// Reject directories and unreadable file metadata.
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(writer, request)
		return
	}

	// Read the entrypoint so ServeContent cannot redirect its URL.
	content, err := io.ReadAll(file)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	http.ServeContent(writer, request, path, info.ModTime(), bytes.NewReader(content))
}

// validRelativePath reports whether path is safe to pass to a file server.
func validRelativePath(path string) bool {
	// Reject empty, absolute, and traversal paths.
	return path != "" && !strings.HasPrefix(path, "/") && fs.ValidPath(path)
}
