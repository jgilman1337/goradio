package logger

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// Configure sets the process-wide log level and resets cached package loggers.
func Configure(level string) error {
	// Parse the log level before mutating process-wide logger state.
	slogLevel, err := parseLevel(level)
	if err != nil {
		return err
	}

	// Hold loggersMu so Get cannot observe a half-replaced cache.
	loggersMu.Lock()
	defer loggersMu.Unlock()

	// If the package log is nil, create a new map.
	if packageLog == nil {
		packageLog = make(map[string]*slog.Logger)
	}
	// Create a new base logger and set it as the default logger.
	baseLog = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slogLevel}))
	packageLog = make(map[string]*slog.Logger)
	slog.SetDefault(baseLog)

	return nil
}

// parseLevel parses a log level string into a slog.Level.
func parseLevel(level string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("invalid log level: %s", level)
	}
}
