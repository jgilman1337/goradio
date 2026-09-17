// Package middleware provides reusable HTTP middleware and static handlers.
package middleware

import (
	"log/slog"
	"net/http"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	loggerpkg "github.com/jgilman1337/goradio/internal/logger"
)

// slogLogFormatter is a middleware that logs the access to the server.
type slogLogFormatter struct {
	// logger receives one info record per completed request.
	logger *slog.Logger
}

// slogLogEntry is a log entry for the slogLogFormatter.
type slogLogEntry struct {
	// logger is the process logger used for this request.
	logger *slog.Logger

	// request is the incoming HTTP request being logged.
	request *http.Request
}

// NewLogEntry creates a new log entry.
func (f *slogLogFormatter) NewLogEntry(r *http.Request) chimiddleware.LogEntry {
	return &slogLogEntry{
		logger:  f.logger,
		request: r,
	}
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

// AccessLogger is a middleware that logs the access to the server.
func AccessLogger(next http.Handler) http.Handler {
	// Chi's RequestLogger calls NewLogEntry once per request.
	return chimiddleware.RequestLogger(&slogLogFormatter{
		logger: loggerpkg.Get(),
	})(next)
}
