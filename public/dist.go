package public

import (
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// DefaultDistDir is the on-disk Vite output directory. The server prefers files
// here over the compile-time embed when they exist.
var DefaultDistDir = "public/dist"

var (
	// embeddedDist is the compile-time UI tree rooted at dist/.
	embeddedDist fs.FS

	// embeddedHTTP is embeddedDist as an http.FileSystem.
	embeddedHTTP http.FileSystem

	// logProductionSourceOnce records which UI source is active.
	logProductionSourceOnce sync.Once
)

func init() {
	// Open the embedded production tree when the module loads.
	root, err := fs.Sub(EmbeddedAssets, "dist")
	if err != nil {
		embeddedDist = EmbeddedAssets
	} else {
		embeddedDist = root
	}
	// Share one http adapter for the embedded tree.
	embeddedHTTP = http.FS(embeddedDist)
}

// preferDiskFileSystem serves a file from disk when public/dist has it.
type preferDiskFileSystem struct {
	// diskRoot is the Vite outDir on the host filesystem.
	diskRoot http.FileSystem
}

// Open returns a file from disk when present, otherwise from the embed.
func (p preferDiskFileSystem) Open(name string) (http.File, error) {
	// Record which source backs the UI the first time a file is opened.
	logProductionSourceOnce.Do(logProductionSource)

	// Prefer the on-disk build so bun run build is visible without recompiling.
	file, err := p.diskRoot.Open(name)
	if err == nil {
		return file, nil
	}

	// Fall back to the binary embed for releases that ship without public/dist.
	return embeddedHTTP.Open(name)
}

// ProductionFileSystem returns the UI file system used by HTTP handlers.
func ProductionFileSystem() http.FileSystem {
	return preferDiskFileSystem{diskRoot: http.Dir(DefaultDistDir)}
}

// logProductionSource logs whether the process reads UI files from disk or embed.
func logProductionSource() {
	// Check for a built shell document beside the running server.
	shellPath := filepath.Join(DefaultDistDir, "index.html")
	info, err := os.Stat(shellPath)
	if err == nil && !info.IsDir() {
		slog.Info("serving public UI from disk", "dir", DefaultDistDir)
		return
	}
	slog.Info("serving public UI from embed")
}