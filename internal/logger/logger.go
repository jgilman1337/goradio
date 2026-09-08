// Package logger provides process-wide, package-named slog loggers.
package logger

import (
	"log/slog"
	"os"
	"path"
	"runtime"
	"strings"
	"sync"
)

var (
	// once initializes the shared handler and package logger cache.
	once sync.Once
	// loggersMu protects packageLog after initialization.
	loggersMu sync.Mutex
	// baseLog is the process-wide slog logger that child loggers wrap.
	baseLog *slog.Logger
	// packageLog caches child loggers keyed by caller package name.
	packageLog map[string]*slog.Logger
)

// Get returns a logger backed by the process-wide singleton handler. The
// caller's package name is included on every record as the logger attribute.
func Get() *slog.Logger {
	// Initialize the shared handler and cache exactly once.
	once.Do(func() {
		baseLog = slog.New(slog.NewTextHandler(os.Stderr, nil))
		packageLog = make(map[string]*slog.Logger)
	})

	// Reuse the cached child logger for this caller's package.
	name := callerPackage()
	loggersMu.Lock()
	defer loggersMu.Unlock()
	if log, ok := packageLog[name]; ok {
		return log
	}

	log := baseLog.With("logger", name)
	packageLog[name] = log
	return log
}

// callerPackage returns the package containing the caller of Get.
func callerPackage() string {
	// Skip callerPackage and Get to inspect the package using the logger.
	pc, _, _, ok := runtime.Caller(2)
	if !ok {
		return "unknown"
	}

	// Extract the package path from the fully qualified function name.
	name := runtime.FuncForPC(pc).Name()
	if slash := strings.LastIndexByte(name, '/'); slash >= 0 {
		if dot := strings.IndexByte(name[slash+1:], '.'); dot >= 0 {
			name = name[:slash+1+dot]
		}
	} else if dot := strings.IndexByte(name, '.'); dot >= 0 {
		name = name[:dot]
	}

	// Keep at most the two package path components nearest to the caller.
	// This preserves useful context such as "http/stations" without
	// including the module's full import path.
	parts := strings.Split(path.Clean(name), "/")
	if len(parts) > 2 {
		parts = parts[len(parts)-2:]
	}

	return strings.Join(parts, "/")
}
