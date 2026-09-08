package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jessevdk/go-flags"
)

// stationsRootEnv is the environment variable for the station manifest tree.
const stationsRootEnv = "GORADIO_STATIONS_ROOT"

// options is the struct that contains the command-line options.
type options struct {
	// StationsRoot is the root directory containing station manifests and audio.
	StationsRoot string `short:"s" long:"stations-root" env:"GORADIO_STATIONS_ROOT" description:"root directory containing station manifests and audio"`
	// ListenAddr is the address the HTTP server binds to.
	ListenAddr string `short:"l" long:"listen-addr" env:"GORADIO_LISTEN_ADDR" description:"address to listen on"`
	// ListenPort is the TCP port the HTTP server binds to.
	ListenPort int `short:"p" long:"listen-port" env:"GORADIO_LISTEN_PORT" description:"port to listen on"`
	// LogLevel is the slog level name (debug, info, warn, error).
	LogLevel string `short:"L" long:"log-level" env:"GORADIO_LOG_LEVEL" description:"log level (debug, info, warn, error)" default:"info"`
}

// defaultOptions returns the default options.
func defaultOptions() *options {
	return &options{
		StationsRoot: "",
		ListenAddr:   "0.0.0.0",
		ListenPort:   8080,
		LogLevel:     "info",
	}
}

// parseOptions parses command-line options and applies environment overrides.
func parseOptions() (*options, error) {
	// Get the default options.
	opts := defaultOptions()

	// Parse the options.
	if _, err := flags.Parse(opts); err != nil {
		var parseErr *flags.Error
		if errors.As(err, &parseErr) && parseErr.Type == flags.ErrHelp {
			return nil, nil
		}
		return nil, err
	}

	// Apply environment overrides.
	if root := strings.TrimSpace(os.Getenv(stationsRootEnv)); root != "" {
		opts.StationsRoot = root
	}
	if strings.TrimSpace(opts.StationsRoot) == "" {
		return nil, fmt.Errorf(
			"stations root is required; set %s or use -stations-root",
			stationsRootEnv,
		)
	}

	return opts, nil
}
