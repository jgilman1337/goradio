// Package pages serves the site shell and its installable app files.
package pages

import (
	"bytes"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	publicassets "github.com/jgilman1337/goradio/public"
)

const (
	// HomePath is the URL for the project about page.
	HomePath = "/"

	// ServiceWorkerPath is the site-wide worker script.
	ServiceWorkerPath = "/sw.js"

	// ManifestPath is the installable web app manifest.
	ManifestPath = "/manifest.webmanifest"

	// FaviconPath is the default browser icon request at the site root.
	FaviconPath = "/favicon.ico"

	// shellFile is the single document for the about, station list, and station pages.
	shellFile = "index.html"

	// serviceWorkerFile is the installable app worker at the dist root.
	serviceWorkerFile = "sw.js"

	// manifestFile is the installable app manifest at the dist root.
	manifestFile = "manifest.webmanifest"

	// faviconFile is the default site icon at the dist root.
	faviconFile = "favicon.ico"
)

// RegisterRoutes registers the site shell and its installable app files.
func RegisterRoutes(router chi.Router) {
	// The about page, station list, and station pages are one document.
	router.Get(HomePath, ServeHome)
	// The worker must live at the site root so its scope covers the shell.
	router.Get(ServiceWorkerPath, ServeServiceWorker)
	router.Get(ManifestPath, ServeWebManifest)
	router.Get(FaviconPath, ServeFavicon)
}

// ServeHome writes the site shell.
func ServeHome(writer http.ResponseWriter, request *http.Request) {
	// The shell is a built document, not a directory index.
	serveEmbedded(writer, request, shellFile, "", "no-store")
}

// ServeStations writes the site shell for the public station list.
func ServeStations(writer http.ResponseWriter, request *http.Request) {
	// The station list page loads its data from the JSON listing.
	serveEmbedded(writer, request, shellFile, "", "no-store")
}

// ServeStationPage writes the site shell for one station.
func ServeStationPage(writer http.ResponseWriter, request *http.Request) {
	// The station page loads its manifest from the station info endpoint.
	serveEmbedded(writer, request, shellFile, "", "no-store")
}

// ServeServiceWorker writes the site worker.
func ServeServiceWorker(writer http.ResponseWriter, request *http.Request) {
	// Browsers revalidate the worker so a new shell can replace an installed app.
	serveEmbedded(writer, request, serviceWorkerFile, "application/javascript; charset=utf-8", "no-cache")
}

// ServeWebManifest writes the installable app manifest.
func ServeWebManifest(writer http.ResponseWriter, request *http.Request) {
	serveEmbedded(writer, request, manifestFile, "application/manifest+json; charset=utf-8", "no-cache")
}

// ServeFavicon writes the site icon for default browser requests.
func ServeFavicon(writer http.ResponseWriter, request *http.Request) {
	serveEmbedded(writer, request, faviconFile, "image/x-icon", "public, max-age=86400")
}

// serveEmbedded writes one file from the production frontend build.
// contentType and cacheControl replace the values ServeContent would choose
// when they are not empty.
func serveEmbedded(writer http.ResponseWriter, request *http.Request, path string, contentType string, cacheControl string) {
	// Open the requested document from disk or the compile-time embed.
	file, err := publicassets.ProductionFileSystem().Open("/" + path)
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
	// Keep an explicit media type when the file extension is not in the standard map.
	if contentType != "" {
		writer.Header().Set("Content-Type", contentType)
	}
	// Keep the worker and manifest revalidated after a new frontend build.
	if cacheControl != "" {
		writer.Header().Set("Cache-Control", cacheControl)
	}
	http.ServeContent(writer, request, path, info.ModTime(), bytes.NewReader(content))
}
