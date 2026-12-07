package station

import (
	"bytes"
	"html"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/http/middleware"
	"github.com/jgilman1337/goradio/internal/http/pages"
	stationmodel "github.com/jgilman1337/goradio/internal/station"
	publicassets "github.com/jgilman1337/goradio/public"
)

const (
	// PlayerPath is the URL for the embedded player UI.
	PlayerPath = "/player"

	// stationPlayerPath is the Chi pattern for a station's player entrypoint.
	stationPlayerPath = "/{id}/player"

	// stationPlayerFilesPath is the URL prefix for every file in a station UI.
	stationPlayerFilesPath = "/{id}/player/*"

	// playerDocumentQuery selects the station player document instead of the site shell.
	playerDocumentQuery = "document"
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
	// Add a trailing slash so relative URLs resolve inside the player directory.
	if !strings.HasSuffix(request.URL.Path, "/") {
		target := *request.URL
		target.Path += "/"
		http.Redirect(writer, request, target.String(), http.StatusPermanentRedirect)
		return
	}

	// Resolve the station referenced by the URL.
	current, ok := h.store.Get(chi.URLParam(request, "id"))
	if !ok || current.Manifest == nil {
		http.NotFound(writer, request)
		return
	}
	// A top-level visit renders the site shell. The shell asks for the station
	// player with ?player=document, including from a frame.
	if wantsSiteShell(request) {
		pages.ServeHome(writer, request)
		return
	}
	if current.Manifest.PlayerUi == nil {
		ServePlayer(writer, request)
		return
	}
	if current.Manifest.PlayerUi.Stylesheet != "" {
		h.serveStationPlayerStylesheet(writer, request, current.Manifest.PlayerUi)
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

	// Serve the configured station entrypoint without FileServer's index redirect.
	servePlayerFile(writer, request, http.Dir(current.Manifest.PlayerUi.RootDir), indexName)
}

// serveStationPlayerStylesheet serves the embedded player with a station CSS
// override layered after the default player stylesheet.
func (h *Handler) serveStationPlayerStylesheet(
	writer http.ResponseWriter,
	request *http.Request,
	playerUI *stationmodel.PlayerUi,
) {
	// Reject incomplete CSS-only configurations and use the default player.
	if playerUI == nil || playerUI.RootDir == "" || !validRelativePath(playerUI.Stylesheet) {
		ServePlayer(writer, request)
		return
	}

	// Verify that the configured stylesheet exists and is a regular file.
	stylesheetPath := filepath.Join(playerUI.RootDir, filepath.FromSlash(playerUI.Stylesheet))
	stylesheetInfo, err := os.Stat(stylesheetPath)
	if err != nil || stylesheetInfo.IsDir() {
		h.logger.Warn(
			"station player stylesheet unavailable; using embedded player",
			"stylesheet", stylesheetPath,
			"error", err,
		)
		ServePlayer(writer, request)
		return
	}

	// Open the embedded default player entrypoint.
	embeddedRoot, err := fs.Sub(publicassets.EmbeddedAssets, "dist")
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	index, err := embeddedRoot.Open("pages/station/player/index.html")
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	defer index.Close()

	// Read the entrypoint before injecting the station stylesheet link.
	content, err := io.ReadAll(index)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	link := []byte(
		`<link rel="stylesheet" href="./` +
			html.EscapeString(playerUI.Stylesheet) +
			`">`,
	)
	injectedHead := append(append([]byte{}, link...), []byte("</head>")...)
	content = bytes.Replace(content, []byte("</head>"), injectedHead, 1)

	// Serve the generated document without redirecting its canonical URL.
	http.ServeContent(
		writer,
		request,
		"index.html",
		stylesheetInfo.ModTime(),
		bytes.NewReader(content),
	)
}

// ServeStationPlayerFile serves a file from a station's configured player directory.
func (h *Handler) ServeStationPlayerFile(writer http.ResponseWriter, request *http.Request) {
	// Resolve the wildcard path captured after /player/.
	h.serveStationPlayerFile(writer, request, chi.URLParam(request, "*"))
}

// serveStationPlayerFile serves one station site file through the shared handler.
func (h *Handler) serveStationPlayerFile(
	writer http.ResponseWriter,
	request *http.Request,
	relativePath string,
) {
	// Resolve the station referenced by the URL.
	current, ok := h.store.Get(chi.URLParam(request, "id"))
	if !ok || current.Manifest == nil || current.Manifest.PlayerUi == nil {
		http.NotFound(writer, request)
		return
	}
	if !validRelativePath(relativePath) {
		http.NotFound(writer, request)
		return
	}

	// Serve the requested site file through the shared static handler.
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

// wantsPlayerDocument reports whether the caller asked for the station player document.
func wantsPlayerDocument(request *http.Request) bool {
	return request != nil && request.URL.Query().Get("player") == playerDocumentQuery
}

// wantsSiteShell reports whether the browser is opening the player as a page.
// A frame or explicit player document request keeps the station player.
func wantsSiteShell(request *http.Request) bool {
	if request == nil || wantsPlayerDocument(request) {
		return false
	}
	return request.Header.Get("Sec-Fetch-Dest") == "document"
}

// validRelativePath reports whether path is safe to pass to a file server.
func validRelativePath(path string) bool {
	// Reject empty, absolute, and traversal paths.
	return path != "" && !strings.HasPrefix(path, "/") && fs.ValidPath(path)
}
