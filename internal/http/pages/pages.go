// Package pages serves the embedded about and station-list documents.
package pages

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"

	"github.com/go-chi/chi/v5"
	publicassets "github.com/jgilman1337/goradio/public"
)

const (
	// HomePath is the URL for the project about page.
	HomePath = "/"

	// homeFile is the embedded about page entrypoint.
	homeFile = "pages/home/index.html"

	// stationsFile is the embedded public station list entrypoint.
	stationsFile = "pages/stations/index.html"
)

// RegisterRoutes registers the about page on router.
func RegisterRoutes(router chi.Router) {
	// Serve the project about page at the site root.
	router.Get(HomePath, ServeHome)
}

// ServeHome writes the embedded about page.
func ServeHome(writer http.ResponseWriter, request *http.Request) {
	// The about page is a built document, not a directory index.
	serveEmbedded(writer, request, homeFile)
}

// ServeStations writes the embedded public station list page.
func ServeStations(writer http.ResponseWriter, request *http.Request) {
	// The station list page loads its data from the JSON listing.
	serveEmbedded(writer, request, stationsFile)
}

// serveEmbedded writes one file from the production frontend build.
func serveEmbedded(writer http.ResponseWriter, request *http.Request, path string) {
	// Open the embedded production build.
	embeddedRoot, err := fs.Sub(publicassets.EmbeddedAssets, "dist")
	if err != nil {
		http.NotFound(writer, request)
		return
	}

	// Open the requested document.
	file, err := embeddedRoot.Open(path)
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

	// Read the document so ServeContent cannot redirect its URL.
	content, err := io.ReadAll(file)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	http.ServeContent(writer, request, path, info.ModTime(), bytes.NewReader(content))
}
