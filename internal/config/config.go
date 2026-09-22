// Package config holds the goradio process configuration.
package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/caarlos0/env/v11"
	"go.yaml.in/yaml/v4"
)

const (
	// DefaultListenAddr is the HTTP bind address when none is set.
	DefaultListenAddr = "0.0.0.0"
	// DefaultListenPort is the HTTP bind port when none is set.
	DefaultListenPort = 8080
	// DefaultLogLevel is the slog level when none is set.
	DefaultLogLevel = "info"
	// DefaultConfigFile is the YAML file loaded from the working directory
	// when --config and GORADIO_CONFIG are omitted.
	DefaultConfigFile = "config.yml"
	// DefaultCORSOrigin permits requests from every origin when no CORS
	// origins are configured.
	DefaultCORSOrigin = "*"
	// DefaultCORSMaxAge is the duration in seconds that browsers cache
	// successful CORS preflight requests.
	DefaultCORSMaxAge = 300
	// maxListenPort is the largest valid TCP port.
	maxListenPort = 65535
	// stationsRootEnv is the environment variable for the station manifest tree.
	stationsRootEnv = "GORADIO_STATIONS_ROOT"
)

// Config is the goradio server process configuration. Station broadcasts are
// configured separately via station manifests.
//
// YAML example:
//
//	stations_root: ./demo
//	listen:
//	  addr: 0.0.0.0
//	  port: 8080
//	log:
//	  level: info
//	cors:
//	  allowed_origins:
//	    - https://radio.example
//	  allowed_methods:
//	    - GET
//	    - OPTIONS
//	  allowed_headers:
//	    - "*"
//	  exposed_headers:
//	    - Icy-MetaInt
//	  allow_credentials: false
//	  max_age: 300
type Config struct {
	// StationsRoot is the root directory containing station manifests and audio.
	StationsRoot string `json:"stations_root" yaml:"stations_root" mapstructure:"stations_root" env:"GORADIO_STATIONS_ROOT"`
	// Listen is the HTTP bind address and port.
	Listen Listen `json:"listen" yaml:"listen" mapstructure:"listen" envPrefix:"GORADIO_LISTEN_"`
	// Log is process-wide logging.
	Log Log `json:"log" yaml:"log" mapstructure:"log" envPrefix:"GORADIO_LOG_"`
	// CORS is the HTTP cross-origin request policy.
	CORS CORS `json:"cors" yaml:"cors" mapstructure:"cors" envPrefix:"GORADIO_CORS_"`
}

// Listen is the HTTP server bind configuration.
type Listen struct {
	// Addr is the address the HTTP server binds to.
	Addr string `json:"addr" yaml:"addr" mapstructure:"addr" env:"ADDR"`
	// Port is the TCP port the HTTP server binds to.
	Port int `json:"port" yaml:"port" mapstructure:"port" env:"PORT"`
}

// Log is process-wide logging configuration.
type Log struct {
	// Level is the slog level name (debug, info, warn, error).
	Level string `json:"level" yaml:"level" mapstructure:"level" env:"LEVEL"`
}

// CORS is HTTP cross-origin request policy configuration.
type CORS struct {
	// AllowedOrigins lists origins that may make cross-origin requests.
	AllowedOrigins []string `json:"allowed_origins" yaml:"allowed_origins" mapstructure:"allowed_origins" env:"ALLOWED_ORIGINS" envSeparator:","`
	// AllowedMethods lists HTTP methods permitted for cross-origin requests.
	AllowedMethods []string `json:"allowed_methods" yaml:"allowed_methods" mapstructure:"allowed_methods" env:"ALLOWED_METHODS" envSeparator:","`
	// AllowedHeaders lists request headers permitted in cross-origin requests.
	AllowedHeaders []string `json:"allowed_headers" yaml:"allowed_headers" mapstructure:"allowed_headers" env:"ALLOWED_HEADERS" envSeparator:","`
	// ExposedHeaders lists response headers visible to cross-origin clients.
	ExposedHeaders []string `json:"exposed_headers" yaml:"exposed_headers" mapstructure:"exposed_headers" env:"EXPOSED_HEADERS" envSeparator:","`
	// AllowCredentials permits browsers to include credentials in requests.
	AllowCredentials bool `json:"allow_credentials" yaml:"allow_credentials" mapstructure:"allow_credentials" env:"ALLOW_CREDENTIALS"`
	// MaxAge is the number of seconds browsers cache CORS preflight results.
	MaxAge int `json:"max_age" yaml:"max_age" mapstructure:"max_age" env:"MAX_AGE"`
}

// Default returns a Config with bind and log defaults and no stations root.
func Default() *Config {
	cfg := &Config{}
	cfg.ApplyDefaults()
	return cfg
}

// ApplyDefaults fills omitted bind and log fields. StationsRoot has no default.
func (c *Config) ApplyDefaults() {
	// Ignore a nil receiver so callers can chain without a prior nil check.
	if c == nil {
		return
	}

	// Bind all interfaces when the listen address is omitted.
	if strings.TrimSpace(c.Listen.Addr) == "" {
		c.Listen.Addr = DefaultListenAddr
	}

	// Use the standard HTTP port when the listen port is omitted.
	if c.Listen.Port == 0 {
		c.Listen.Port = DefaultListenPort
	}

	// Keep the process on info unless a level was provided.
	if strings.TrimSpace(c.Log.Level) == "" {
		c.Log.Level = DefaultLogLevel
	}

	// Permit all origins when the CORS policy is omitted.
	if len(c.CORS.AllowedOrigins) == 0 {
		c.CORS.AllowedOrigins = []string{DefaultCORSOrigin}
	}

	// Permit the methods required by the radio API when the CORS policy is omitted.
	if len(c.CORS.AllowedMethods) == 0 {
		c.CORS.AllowedMethods = defaultCORSMethods()
	}

	// Permit all request headers when the CORS policy is omitted.
	if len(c.CORS.AllowedHeaders) == 0 {
		c.CORS.AllowedHeaders = []string{"*"}
	}

	// Expose the radio metadata headers required by stream clients.
	if len(c.CORS.ExposedHeaders) == 0 {
		c.CORS.ExposedHeaders = defaultCORSExposedHeaders()
	}

	// Keep credentials disabled unless explicitly enabled.
	// The zero value already provides this default.

	// Cache preflight responses for five minutes when omitted.
	if c.CORS.MaxAge == 0 {
		c.CORS.MaxAge = DefaultCORSMaxAge
	}
}

// Validate reports whether required fields are present and in range, and
// whether stations_root names an existing directory.
func (c *Config) Validate() error {
	// A nil config cannot be used to start the server.
	if c == nil {
		return fmt.Errorf("config is required")
	}

	// StationsRoot is the only required process setting and must exist on disk.
	if err := validateStationsRoot(c.StationsRoot); err != nil {
		return err
	}

	// Reject ports that cannot be bound.
	if c.Listen.Port < 1 || c.Listen.Port > maxListenPort {
		return fmt.Errorf("listen.port %d is out of range 1-%d", c.Listen.Port, maxListenPort)
	}

	// Reject slog names the logger cannot parse.
	if err := validateLogLevel(c.Log.Level); err != nil {
		return err
	}

	return nil
}

// defaultCORSMethods returns the HTTP methods used by the default CORS policy.
func defaultCORSMethods() []string {
	return []string{"GET", "HEAD", "OPTIONS"}
}

// defaultCORSExposedHeaders returns response headers visible to stream clients.
func defaultCORSExposedHeaders() []string {
	return []string{"Icy-MetaInt", "Icy-Metaint", "icy-name", "icy-genre", "icy-br", "icy-description", "icy-url", "icy-pub", "ice-audio-info"}
}

// ListenAddress returns the HTTP bind string in host:port form.
func (c *Config) ListenAddress() string {
	// A nil config has no bind address.
	if c == nil {
		return ""
	}

	return net.JoinHostPort(c.Listen.Addr, strconv.Itoa(c.Listen.Port))
}

// Load decodes YAML into c. Omitted keys keep c's current values.
func (c *Config) Load(data []byte) error {
	// A nil receiver cannot receive decoded fields.
	if c == nil {
		return fmt.Errorf("config is required")
	}

	if err := yaml.Unmarshal(data, c); err != nil {
		return err
	}

	return nil
}

// LoadEnv overlays set environment variables onto c. Unset variables leave
// existing values in place.
func (c *Config) LoadEnv() error {
	// A nil receiver cannot receive decoded fields.
	if c == nil {
		return fmt.Errorf("config is required")
	}

	// Overlay only variables that are actually set.
	if err := env.Parse(c); err != nil {
		return fmt.Errorf("parse environment: %w", err)
	}

	return nil
}

// LoadFile decodes YAML from path into c. Relative stations_root values are
// resolved against the file's directory. Omitted keys keep c's current values.
func (c *Config) LoadFile(path string) error {
	// A nil receiver cannot receive decoded fields.
	if c == nil {
		return fmt.Errorf("config is required")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config %q: %w", path, err)
	}

	if err := c.Load(data); err != nil {
		return fmt.Errorf("parse config %q: %w", path, err)
	}

	c.resolveRelative(filepath.Dir(path))
	return nil
}

// resolveRelative joins relative StationsRoot against baseDir.
func (c *Config) resolveRelative(baseDir string) {
	// Ignore a nil receiver or a missing base directory.
	if c == nil || strings.TrimSpace(baseDir) == "" {
		return
	}

	root := strings.TrimSpace(c.StationsRoot)
	// Leave an omitted root unset so Validate can report it.
	if root == "" {
		return
	}

	// Absolute paths already point at a concrete tree.
	if filepath.IsAbs(root) {
		c.StationsRoot = root
		return
	}

	c.StationsRoot = filepath.Join(baseDir, root)
}

// validateStationsRoot requires a non-empty path that names an existing directory.
func validateStationsRoot(root string) error {
	root = strings.TrimSpace(root)
	// Tell the user how to provide the required value when it is omitted.
	if root == "" {
		return fmt.Errorf(
			"stations_root is required; set it in the config file or %s",
			stationsRootEnv,
		)
	}

	info, err := os.Stat(root)
	// Surface missing paths and permission errors with the configured value.
	if err != nil {
		return fmt.Errorf("stations_root %q: %w", root, err)
	}

	// Reject files and other non-directory nodes.
	if !info.IsDir() {
		return fmt.Errorf("stations_root %q is not a directory", root)
	}

	return nil
}

// validateLogLevel accepts the slog names logger.Configure understands.
func validateLogLevel(level string) error {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug", "error", "info", "warn", "warning":
		return nil
	default:
		return fmt.Errorf("invalid log.level: %s", level)
	}
}
