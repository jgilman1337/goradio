package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/caarlos0/env/v11"
)

// envFile is the YAML path taken from the environment when -config is omitted.
type envFile struct {
	// ConfigPath is the server YAML file from GORADIO_CONFIG.
	ConfigPath string `env:"GORADIO_CONFIG"`
}

// Parse loads process configuration from a YAML file and GORADIO_* variables.
// Defaults are applied first, then ./config.yml or -config, then env.
// A nil config and nil error means the user requested help.
func Parse() (*Config, error) {
	return parse(os.Args[1:], os.Stderr)
}

// parse decodes arguments with the standard library flag set.
func parse(arguments []string, helpOut io.Writer) (*Config, error) {
	fs := flag.NewFlagSet("goradio", flag.ContinueOnError)
	fs.SetOutput(helpOut)

	var configPath string
	// -config selects the YAML file. Station and listen settings live in that
	// file or in GORADIO_* environment variables.
	fs.StringVar(&configPath, "config", "", "path to a YAML file with server settings (default: ./config.yml) [$GORADIO_CONFIG]")
	fs.StringVar(&configPath, "c", "", "alias for -config")

	if err := fs.Parse(arguments); err != nil {
		// Return nil when the user requested help.
		if errors.Is(err, flag.ErrHelp) {
			return nil, nil
		}
		return nil, err
	}

	// Reject leftover positional arguments so old operational flags fail loudly.
	if fs.NArg() > 0 {
		return nil, fmt.Errorf("unexpected argument %q; configure the server in %s or GORADIO_*", fs.Arg(0), DefaultConfigFile)
	}

	return fromConfigPath(configPath)
}

// fromConfigPath builds a Config from defaults, YAML, and env overlays.
func fromConfigPath(configPath string) (*Config, error) {
	cfg := Default()

	path, err := resolveConfigPath(configPath)
	if err != nil {
		return nil, err
	}

	// Load the YAML file before env overlays so GORADIO_* can override it.
	if path != "" {
		if err := cfg.LoadFile(path); err != nil {
			return nil, err
		}
	}

	if err := cfg.LoadEnv(); err != nil {
		return nil, err
	}

	cfg.ApplyDefaults()

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// resolveConfigPath prefers -config, then GORADIO_CONFIG, then $PWD/config.yml.
func resolveConfigPath(configPath string) (string, error) {
	// Prefer an explicit CLI path when the user passed -config.
	if configPath != "" {
		return configPath, nil
	}

	var src envFile
	// GORADIO_CONFIG overrides the working-directory default file.
	if err := env.Parse(&src); err != nil {
		return "", err
	}
	if src.ConfigPath != "" {
		return src.ConfigPath, nil
	}

	return defaultConfigPath()
}

// defaultConfigPath returns $PWD/config.yml when that file exists.
func defaultConfigPath() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("working directory: %w", err)
	}

	path := filepath.Join(wd, DefaultConfigFile)
	info, err := os.Stat(path)
	// A missing default file is optional; env vars can still start the server.
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("stat config %q: %w", path, err)
	}

	// Reject a default path that exists but is not a regular file.
	if info.IsDir() {
		return "", fmt.Errorf("config %q is a directory", path)
	}

	return path, nil
}
