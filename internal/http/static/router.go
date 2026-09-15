// Package static serves the public web assets.
package static

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	loggerpkg "github.com/jgilman1337/goradio/internal/logger"
)

const (
	// Prefix is the URL prefix for public assets.
	Prefix = "/static"

	// filePattern matches every path below Prefix.
	filePattern = "/*"

	// DefaultRoot is the directory containing public assets.
	DefaultRoot = "public"
)

var (
	// DefaultBlacklist contains path components that are never served by the
	// static handler.
	DefaultBlacklist = map[string]struct{}{
		"node_modules": {},
		".git":         {},
	}

	// defaultBlacklistSuffixes contains file suffixes that are never served.
	defaultBlacklistSuffixes = []string{
		".html",
		".htm",
		".tmpl",
		".gotmpl",
	}
)

// Handler serves files below a configured public directory.
type Handler struct {
	// root is the cleaned absolute directory from which files are served.
	root string

	// logger records denied static file requests.
	logger *slog.Logger

	// blacklist contains denied path components.
	blacklist map[string]struct{}

	// blacklistSuffixes contains denied file suffixes.
	blacklistSuffixes []string

	// files serves files after the handler has applied its path checks.
	files http.Handler
}

// New creates a static file handler for the public directory.
func New(logger *slog.Logger) *Handler {
	// Use the process logger when the caller does not provide one.
	if logger == nil {
		logger = loggerpkg.Get()
	}

	// Resolve the conventional public directory relative to the process
	// working directory.
	root := DefaultRoot
	// Make the root stable so URL paths cannot escape it through relative
	// filesystem resolution.
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		absoluteRoot = filepath.Clean(root)
	}
	absoluteRoot = filepath.Clean(absoluteRoot)

	// Copy the default map so callers cannot mutate package configuration
	// through a handler.
	blacklist := make(map[string]struct{}, len(DefaultBlacklist))
	for entry := range DefaultBlacklist {
		blacklist[entry] = struct{}{}
	}

	return &Handler{
		root:              absoluteRoot,
		logger:            logger,
		blacklist:         blacklist,
		blacklistSuffixes: append([]string(nil), defaultBlacklistSuffixes...),
		files:             http.FileServer(http.Dir(absoluteRoot)),
	}
}

// RegisterRoutes registers the static file route on router.
func (h *Handler) RegisterRoutes(router chi.Router) {
	router.Route(Prefix, func(r chi.Router) {
		r.Handle(filePattern, h)
	})
}

// ServeHTTP serves an allowed public file or responds with not found.
func (h *Handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	// Normalize the URL path before mapping it to the filesystem.
	requestPath := strings.TrimPrefix(request.URL.Path, Prefix)
	requestPath = filepath.Clean(filepath.FromSlash(requestPath))
	requestPath = strings.TrimPrefix(requestPath, string(filepath.Separator))

	// Reject malformed, blacklisted, missing, symlinked, and directory paths.
	if h.isDenied(requestPath) {
		h.logger.Debug("static file request denied", "path", request.URL.Path)
		http.NotFound(writer, request)
		return
	}

	// FileServer provides range requests, content types, and conditional
	// requests after the path has passed the checks above.
	request.URL.Path = "/" + requestPath
	h.files.ServeHTTP(writer, request)
}

// isDenied reports whether path must not be served.
func (h *Handler) isDenied(path string) bool {
	// Reject paths that could escape the configured root or match the
	// configured blacklist before touching the filesystem.
	if path == ".." || strings.HasPrefix(path, ".."+string(filepath.Separator)) || h.isBlacklisted(path) {
		return true
	}

	// Resolve symlinks before serving so a public symlink cannot expose a file
	// outside the configured root.
	fullPath := filepath.Join(h.root, path)
	realPath, err := filepath.EvalSymlinks(fullPath)
	if err != nil || !withinRoot(h.root, realPath) {
		return true
	}

	// Do not expose directory listings. Public assets must be requested as
	// files, and this also prevents a directory from revealing blacklisted
	// names.
	info, err := os.Stat(realPath)
	return err != nil || info.IsDir()
}

// isBlacklisted reports whether path contains a denied component or suffix.
func (h *Handler) isBlacklisted(path string) bool {
	// Compare normalized path components and the complete relative path.
	components := strings.Split(filepath.ToSlash(path), "/")
	normalizedPath := filepath.ToSlash(path)
	for _, component := range components {
		// Map lookups make exact component checks constant time.
		if _, blocked := h.blacklist[component]; blocked {
			return true
		}
	}

	// Suffix checks remain a short linear scan because they are pattern
	// matches rather than exact keys.
	for _, suffix := range h.blacklistSuffixes {
		if strings.HasSuffix(normalizedPath, suffix) {
			return true
		}
	}

	return false
}

// withinRoot reports whether path is root itself or a descendant of root.
func withinRoot(root, path string) bool {
	// Rel avoids prefix confusion such as /public-old matching /public.
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}
