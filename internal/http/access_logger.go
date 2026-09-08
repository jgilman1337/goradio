package http

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	loggerpkg "github.com/jgilman1337/goradio/internal/logger"
)

// AccessLogger is a middleware that logs the access to the server.
func AccessLogger(next http.Handler) http.Handler {
	return middleware.RequestLogger(&slogLogFormatter{
		logger: loggerpkg.Get(),
	})(next)
}

// slogLogFormatter is a middleware that logs the access to the server.
type slogLogFormatter struct {
	logger *slog.Logger
}

// NewLogEntry creates a new log entry.
func (f *slogLogFormatter) NewLogEntry(r *http.Request) middleware.LogEntry {
	return &slogLogEntry{
		logger:  f.logger,
		request: r,
	}
}

// slogLogEntry is a log entry for the slogLogFormatter.
type slogLogEntry struct {
	logger  *slog.Logger
	request *http.Request
}

// Write writes the log entry.
func (e *slogLogEntry) Write(status, bytes int, _ http.Header, elapsed time.Duration, _ interface{}) {
	e.logger.Info("http request",
		"method", e.request.Method,
		"uri", e.request.RequestURI,
		"status", status,
		"bytes", bytes,
		"duration", elapsed,
		"remote_addr", e.request.RemoteAddr,
	)
}

// Panic writes the panic log entry.
func (e *slogLogEntry) Panic(value interface{}, stack []byte) {
	e.logger.Error("http panic",
		"method", e.request.Method,
		"uri", e.request.RequestURI,
		"panic", value,
		"stack", string(stack),
	)
}
