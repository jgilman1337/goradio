// Package static serves the public web assets.
package static

import (
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	loggerpkg "github.com/jgilman1337/goradio/internal/logger"
	publicassets "github.com/jgilman1337/goradio/public"
)

const (
	// Prefix is the URL prefix for public assets.
	Prefix = "/static"

	// filePattern matches every path below Prefix.
	filePattern = "/*"

	// DefaultRoot is the optional directory for user-provided UI files.
	DefaultRoot = "public"
)

var (
	// DefaultBlacklist contains path components that are never served by the
	// static handler.
	DefaultBlacklist = map[string]struct{}{
		"node_modules": {},
		".git":         {},
	}
)

// Handler serves files below a configured public directory.
type Handler struct {
	// logger records denied static file requests.
	logger *slog.Logger

	// blacklist contains denied path components.
	blacklist map[string]struct{}

	// embeddedFiles serves the built player and fallback UI.
	embeddedFiles http.FileSystem

	// userFiles serves user-provided HTML and CSS overrides.
	userFiles http.FileSystem
}

// New creates a static file handler for the embedded production UI.
func New(logger *slog.Logger) *Handler {
	// Use the process logger when the caller does not provide one.
	if logger == nil {
		logger = loggerpkg.Get()
	}

	// Copy the default map so callers cannot mutate package configuration
	// through a handler.
	blacklist := make(map[string]struct{}, len(DefaultBlacklist))
	for entry := range DefaultBlacklist {
		blacklist[entry] = struct{}{}
	}

	embeddedRoot, err := fs.Sub(publicassets.EmbeddedAssets, "dist")
	if err != nil {
		logger.Error("unable to open embedded public assets", "error", err)
		embeddedRoot = publicassets.EmbeddedAssets
	}

	return &Handler{
		logger:        logger,
		blacklist:     blacklist,
		embeddedFiles: http.FS(embeddedRoot),
		userFiles:     http.Dir(DefaultRoot),
	}
}

// RegisterRoutes registers the player and static asset routes on router.
func (h *Handler) RegisterRoutes(router chi.Router) {
	router.Route(Prefix, func(r chi.Router) {
		r.Handle(filePattern, h)
	})
}

// ServeHTTP serves an allowed public file or responds with not found.
func (h *Handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	// Normalize the URL path before mapping it to the filesystem.
	requestPath := strings.TrimPrefix(request.URL.Path, Prefix)
	requestPath = strings.TrimPrefix(requestPath, "/")
	if requestPath == "" {
		// Serve the application entry point for the static root.
		requestPath = "src/pages/station/player-svelte/index.html"
	}

	// Reject malformed, blacklisted, missing, symlinked, and directory paths.
	if h.isDenied(requestPath) {
		h.logger.Debug("static file request denied", "path", request.URL.Path)
		http.NotFound(writer, request)
		return
	}

	// FileServer provides range requests, content types, and conditional
	// requests after the path has passed the checks above.
	request.URL.Path = "/" + requestPath
	http.FileServer(h.filesFor(requestPath)).ServeHTTP(writer, request)
}

// isDenied reports whether path is malformed or contains a blacklisted
// component.
func (h *Handler) isDenied(path string) bool {
	// Reject paths that could escape either filesystem or match the configured
	// blacklist before touching either filesystem.
	return !fs.ValidPath(path) || h.isBlacklisted(path)
}

// filesFor selects the filesystem allowed to serve path.
func (h *Handler) filesFor(path string) http.FileSystem {
	// User HTML and CSS can override the embedded UI shell and styles.
	extension := strings.ToLower(filepath.Ext(path))
	if extension == ".html" || extension == ".htm" || extension == ".css" {
		if fileExists(h.userFiles, path) {
			return h.userFiles
		}
	}

	// Embedded files always win for matching paths, which prevents a user file
	// from replacing the player JavaScript or its bundled runtime dependencies.
	if fileExists(h.embeddedFiles, path) {
		return h.embeddedFiles
	}

	// Allow additional user assets, such as custom images or JavaScript.
	return h.userFiles
}

// fileExists reports whether path is a regular file in files.
func fileExists(files http.FileSystem, path string) bool {
	// Open through http.FileSystem so both http.FS and http.Dir share the same
	// selection logic.
	file, err := files.Open("/" + path)
	if err != nil {
		return false
	}
	defer file.Close()

	// Directories are never served because the handler does not expose listings.
	info, err := file.Stat()
	return err == nil && !info.IsDir()
}

// isBlacklisted reports whether path contains a denied component.
func (h *Handler) isBlacklisted(path string) bool {
	// Compare normalized path components and the complete relative path.
	components := strings.Split(path, "/")
	for _, component := range components {
		// Map lookups make exact component checks constant time.
		if _, blocked := h.blacklist[component]; blocked {
			return true
		}
	}

	return false
}
