package logger

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"
)

const (
	// ansiPurple is a 256-color violet for debug (blue-heavy, not magenta).
	ansiPurple = 99
	// ansiRed is the ANSI color for error and fatal.
	ansiRed = 1
	// ansiWhite is the ANSI color for info.
	ansiWhite = 7
	// ansiYellow is the ANSI color for warnings.
	ansiYellow = 3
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
	baseLog = slog.New(newHandler(slogLevel))
	packageLog = make(map[string]*slog.Logger)
	slog.SetDefault(baseLog)

	return nil
}

// newHandler writes tinted text when stderr is a terminal, and plain text
// when logs are piped or redirected.
func newHandler(level slog.Leveler) slog.Handler {
	w := os.Stderr
	return tint.NewTextHandler(w, &tint.Options{
		Level:       level,
		NoColor:     !stderrIsTTY(w),
		ReplaceAttr: tintLevel,
	})
}

// parseLevel parses a log level string into a slog.Level.
func parseLevel(level string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug, nil
	case "error":
		return slog.LevelError, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	default:
		return slog.LevelInfo, fmt.Errorf("invalid log level: %s", level)
	}
}

// stderrIsTTY reports whether w is an interactive terminal. Cygwin/MSYS
// PTYs are included. NO_COLOR disables color even on a TTY.
func stderrIsTTY(w *os.File) bool {
	if w == nil {
		return false
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fd := w.Fd()
	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}

// tintLevel colors the level tag: purple debug, white info, yellow warn,
// red error and anything at or above error (including a custom fatal).
func tintLevel(groups []string, a slog.Attr) slog.Attr {
	if a.Key != slog.LevelKey || len(groups) != 0 {
		return a
	}
	level, ok := a.Value.Any().(slog.Level)
	if !ok {
		return a
	}
	switch {
	case level < slog.LevelInfo:
		return tint.Attr(ansiPurple, a)
	case level < slog.LevelWarn:
		return tint.Attr(ansiWhite, a)
	case level < slog.LevelError:
		return tint.Attr(ansiYellow, a)
	default:
		return tint.Attr(ansiRed, a)
	}
}
