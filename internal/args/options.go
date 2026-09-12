// Package args parses goradio command-line arguments and environment overrides.
package args

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jessevdk/go-flags"
)

// stationsRootEnv is the environment variable for the station manifest tree.
const stationsRootEnv = "GORADIO_STATIONS_ROOT"

// Options contains the command-line options for the goradio server.
type Options struct {
	// StationsRoot is the root directory containing station manifests and audio.
	StationsRoot string `short:"s" long:"stations-root" env:"GORADIO_STATIONS_ROOT" description:"root directory containing station manifests and audio"`
	// ListenAddr is the address the HTTP server binds to.
	ListenAddr string `short:"l" long:"listen-addr" env:"GORADIO_LISTEN_ADDR" description:"address to listen on"`
	// ListenPort is the TCP port the HTTP server binds to.
	ListenPort int `short:"p" long:"listen-port" env:"GORADIO_LISTEN_PORT" description:"port to listen on"`
	// LogLevel is the slog level name (debug, info, warn, error).
	LogLevel string `short:"L" long:"log-level" env:"GORADIO_LOG_LEVEL" description:"log level (debug, info, warn, error)" default:"info"`
}

// Parse parses command-line options and applies environment overrides.
func Parse() (*Options, error) {
	// Get the default options.
	opts := defaultOptions()

	// Parse the options.
	if _, err := flags.Parse(opts); err != nil {
		// Return nil when the user requested help.
		var parseErr *flags.Error
		if errors.As(err, &parseErr) && parseErr.Type == flags.ErrHelp {
			return nil, nil
		}

		// Return any other parsing error to the caller.
		return nil, err
	}

	// Apply environment overrides.
	if root := strings.TrimSpace(os.Getenv(stationsRootEnv)); root != "" {
		// Prefer the explicitly supported stations root environment variable.
		opts.StationsRoot = root
	}

	// Validate that a stations root was provided.
	if strings.TrimSpace(opts.StationsRoot) == "" {
		// Tell the user how to provide the required value.
		return nil, fmt.Errorf(
			"stations root is required; set %s or use -stations-root",
			stationsRootEnv,
		)
	}

	// Return the parsed options.
	return opts, nil
}

// defaultOptions returns the default command-line options.
func defaultOptions() *Options {
	// Return the server defaults.
	return &Options{
		StationsRoot: "",
		ListenAddr:   "0.0.0.0",
		ListenPort:   8080,
		LogLevel:     "info",
	}
}
