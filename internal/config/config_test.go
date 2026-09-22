package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestDefaultFillsBindAndLogLeavesStationsRootEmpty is the process baseline.
func TestDefaultFillsBindAndLogLeavesStationsRootEmpty(t *testing.T) {
	cfg := Default()
	if cfg.StationsRoot != "" {
		t.Fatalf("StationsRoot = %q, want empty", cfg.StationsRoot)
	}
	if cfg.Listen.Addr != DefaultListenAddr {
		t.Fatalf("Listen.Addr = %q, want %q", cfg.Listen.Addr, DefaultListenAddr)
	}
	if cfg.Listen.Port != DefaultListenPort {
		t.Fatalf("Listen.Port = %d, want %d", cfg.Listen.Port, DefaultListenPort)
	}
	if cfg.Log.Level != DefaultLogLevel {
		t.Fatalf("Log.Level = %q, want %q", cfg.Log.Level, DefaultLogLevel)
	}
	if len(cfg.CORS.AllowedOrigins) != 1 || cfg.CORS.AllowedOrigins[0] != DefaultCORSOrigin {
		t.Fatalf("CORS.AllowedOrigins = %#v, want [%q]", cfg.CORS.AllowedOrigins, DefaultCORSOrigin)
	}
	wantMethods := []string{"GET", "HEAD", "OPTIONS"}
	if fmt.Sprint(cfg.CORS.AllowedMethods) != fmt.Sprint(wantMethods) {
		t.Fatalf("CORS.AllowedMethods = %#v, want %#v", cfg.CORS.AllowedMethods, wantMethods)
	}
}

// TestValidateRequiresStationsRootAndRejectsBadPortAndLevel covers the checks
// applied after CLI and YAML overlays.
func TestValidateRequiresStationsRootAndRejectsBadPortAndLevel(t *testing.T) {
	cfg := Default()
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() = nil, want stations_root error")
	}

	cfg.StationsRoot = filepath.Join(t.TempDir(), "missing")
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() = nil, want missing stations_root error")
	}

	filePath := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(filePath, []byte("nope"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	cfg.StationsRoot = filePath
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() = nil, want stations_root not a directory error")
	}

	cfg.StationsRoot = t.TempDir()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}

	cfg.Listen.Port = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() = nil, want listen.port error")
	}
	cfg.Listen.Port = DefaultListenPort

	cfg.Log.Level = "nope"
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() = nil, want log.level error")
	}
}

// TestListenAddressJoinsHostAndPort formats the HTTP bind string.
func TestListenAddressJoinsHostAndPort(t *testing.T) {
	cfg := Default()
	got := cfg.ListenAddress()
	want := "0.0.0.0:8080"
	if got != want {
		t.Fatalf("ListenAddress() = %q, want %q", got, want)
	}
}

// TestLoadKeepsDefaultsForOmittedYAMLKeys lets a partial server file work.
func TestLoadKeepsDefaultsForOmittedYAMLKeys(t *testing.T) {
	cfg := Default()
	err := cfg.Load([]byte("stations_root: /radio\nlisten:\n  port: 9999\n"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.StationsRoot != "/radio" {
		t.Fatalf("StationsRoot = %q, want /radio", cfg.StationsRoot)
	}
	if cfg.Listen.Addr != DefaultListenAddr {
		t.Fatalf("Listen.Addr = %q, want %q", cfg.Listen.Addr, DefaultListenAddr)
	}
	if cfg.Listen.Port != 9999 {
		t.Fatalf("Listen.Port = %d, want 9999", cfg.Listen.Port)
	}
	if cfg.Log.Level != DefaultLogLevel {
		t.Fatalf("Log.Level = %q, want %q", cfg.Log.Level, DefaultLogLevel)
	}
}

// TestLoadFileResolvesRelativeStationsRootAgainstTheYAMLDirectory matches
// station manifest path handling.
func TestLoadFileResolvesRelativeStationsRootAgainstTheYAMLDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "goradio.yml")
	body := []byte("stations_root: ./stations\nlog:\n  level: debug\n")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "stations"), 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}

	cfg := Default()
	if err := cfg.LoadFile(path); err != nil {
		t.Fatalf("LoadFile() error = %v", err)
	}
	wantRoot := filepath.Join(dir, "stations")
	if cfg.StationsRoot != wantRoot {
		t.Fatalf("StationsRoot = %q, want %q", cfg.StationsRoot, wantRoot)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("Log.Level = %q, want debug", cfg.Log.Level)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

// TestLoadReadsCORSOrigins verifies the cross-origin policy is configurable.
func TestLoadReadsCORSOrigins(t *testing.T) {
	cfg := Default()
	err := cfg.Load([]byte("stations_root: /radio\ncors:\n  allowed_origins:\n    - https://radio.example\n    - https://admin.example\n  allowed_methods:\n    - GET\n    - OPTIONS\n  allowed_headers:\n    - Icy-Metadata\n  exposed_headers:\n    - Icy-MetaInt\n  allow_credentials: true\n  max_age: 600\n"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := []string{"https://radio.example", "https://admin.example"}
	if len(cfg.CORS.AllowedOrigins) != len(want) {
		t.Fatalf("CORS.AllowedOrigins = %#v, want %#v", cfg.CORS.AllowedOrigins, want)
	}
	for index, origin := range want {
		if cfg.CORS.AllowedOrigins[index] != origin {
			t.Fatalf("CORS.AllowedOrigins[%d] = %q, want %q", index, cfg.CORS.AllowedOrigins[index], origin)
		}
	}
	wantMethods := []string{"GET", "OPTIONS"}
	if fmt.Sprint(cfg.CORS.AllowedMethods) != fmt.Sprint(wantMethods) {
		t.Fatalf("CORS.AllowedMethods = %#v, want %#v", cfg.CORS.AllowedMethods, wantMethods)
	}
	if fmt.Sprint(cfg.CORS.AllowedHeaders) != fmt.Sprint([]string{"Icy-Metadata"}) {
		t.Fatalf("CORS.AllowedHeaders = %#v, want [Icy-Metadata]", cfg.CORS.AllowedHeaders)
	}
	if fmt.Sprint(cfg.CORS.ExposedHeaders) != fmt.Sprint([]string{"Icy-MetaInt"}) {
		t.Fatalf("CORS.ExposedHeaders = %#v, want [Icy-MetaInt]", cfg.CORS.ExposedHeaders)
	}
	if !cfg.CORS.AllowCredentials {
		t.Fatal("CORS.AllowCredentials = false, want true")
	}
	if cfg.CORS.MaxAge != 600 {
		t.Fatalf("CORS.MaxAge = %d, want 600", cfg.CORS.MaxAge)
	}
}

// TestLoadEnvAppliesNestedEnvPrefixTags proves env/v11 concatenates
// envPrefix on Listen/Log with the nested env names, so GORADIO_LISTEN_PORT
// maps to Listen.Port and unprefixed decoys are ignored.
func TestLoadEnvAppliesNestedEnvPrefixTags(t *testing.T) {
	unsetConfigEnv(t)

	t.Setenv("ADDR", "8.8.8.8")
	t.Setenv("PORT", "1111")
	t.Setenv("LEVEL", "error")
	t.Setenv("GORADIO_LISTEN_ADDR", "127.0.0.1")
	t.Setenv("GORADIO_LISTEN_PORT", "9090")
	t.Setenv("GORADIO_LOG_LEVEL", "debug")
	t.Setenv("GORADIO_CORS_ALLOWED_ORIGINS", "https://radio.example,https://admin.example")
	t.Setenv("GORADIO_CORS_ALLOWED_METHODS", "GET,OPTIONS")

	cfg := Default()
	if err := cfg.LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() error = %v", err)
	}
	if cfg.Listen.Addr != "127.0.0.1" {
		t.Fatalf("Listen.Addr = %q, want 127.0.0.1 from GORADIO_LISTEN_ADDR", cfg.Listen.Addr)
	}
	if cfg.Listen.Port != 9090 {
		t.Fatalf("Listen.Port = %d, want 9090 from GORADIO_LISTEN_PORT", cfg.Listen.Port)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("Log.Level = %q, want debug from GORADIO_LOG_LEVEL", cfg.Log.Level)
	}
	wantOrigins := []string{"https://radio.example", "https://admin.example"}
	if len(cfg.CORS.AllowedOrigins) != len(wantOrigins) {
		t.Fatalf("CORS.AllowedOrigins = %#v, want %#v", cfg.CORS.AllowedOrigins, wantOrigins)
	}
	for index, origin := range wantOrigins {
		if cfg.CORS.AllowedOrigins[index] != origin {
			t.Fatalf("CORS.AllowedOrigins[%d] = %q, want %q", index, cfg.CORS.AllowedOrigins[index], origin)
		}
	}
	wantMethods := []string{"GET", "OPTIONS"}
	if fmt.Sprint(cfg.CORS.AllowedMethods) != fmt.Sprint(wantMethods) {
		t.Fatalf("CORS.AllowedMethods = %#v, want %#v", cfg.CORS.AllowedMethods, wantMethods)
	}
}
