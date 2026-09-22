package config

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// TestParseAppliesEnvOverDefaults starts from Default and overlays GORADIO_*.
func TestParseAppliesEnvOverDefaults(t *testing.T) {
	unsetConfigEnv(t)

	root := t.TempDir()
	t.Setenv("GORADIO_STATIONS_ROOT", root)
	t.Setenv("GORADIO_LISTEN_ADDR", "127.0.0.1")
	t.Setenv("GORADIO_LISTEN_PORT", "9090")
	t.Setenv("GORADIO_LOG_LEVEL", "debug")

	cfg, err := parse(nil, io.Discard)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if cfg.StationsRoot != root {
		t.Fatalf("StationsRoot = %q, want %q", cfg.StationsRoot, root)
	}
	if cfg.Listen.Addr != "127.0.0.1" {
		t.Fatalf("Listen.Addr = %q, want 127.0.0.1", cfg.Listen.Addr)
	}
	if cfg.Listen.Port != 9090 {
		t.Fatalf("Listen.Port = %d, want 9090", cfg.Listen.Port)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("Log.Level = %q, want debug", cfg.Log.Level)
	}
}

// TestParseRequiresStationsRoot matches the previous contract.
func TestParseRequiresStationsRoot(t *testing.T) {
	unsetConfigEnv(t)

	_, err := parse(nil, io.Discard)
	if err == nil {
		t.Fatal("parse() error = nil, want stations_root error")
	}
}

// TestParseYAMLThenEnvOverlayLetsEnvWin loads a server YAML file first.
func TestParseYAMLThenEnvOverlayLetsEnvWin(t *testing.T) {
	unsetConfigEnv(t)

	dir := t.TempDir()
	path := filepath.Join(dir, "server.yml")
	body := []byte("stations_root: ./from-yaml\nlisten:\n  addr: 10.0.0.1\n  port: 1111\nlog:\n  level: warn\n")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "from-yaml"), 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}

	t.Setenv("GORADIO_LISTEN_PORT", "2222")

	cfg, err := parse([]string{"-config", path}, io.Discard)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}

	wantRoot := filepath.Join(dir, "from-yaml")
	if cfg.StationsRoot != wantRoot {
		t.Fatalf("StationsRoot = %q, want %q", cfg.StationsRoot, wantRoot)
	}
	if cfg.Listen.Addr != "10.0.0.1" {
		t.Fatalf("Listen.Addr = %q, want 10.0.0.1", cfg.Listen.Addr)
	}
	if cfg.Listen.Port != 2222 {
		t.Fatalf("Listen.Port = %d, want 2222", cfg.Listen.Port)
	}
	if cfg.Log.Level != "warn" {
		t.Fatalf("Log.Level = %q, want warn", cfg.Log.Level)
	}
}

// TestParseUsesStationsRootEnv keeps the previous environment contract.
func TestParseUsesStationsRootEnv(t *testing.T) {
	unsetConfigEnv(t)
	root := t.TempDir()
	t.Setenv("GORADIO_STATIONS_ROOT", root)

	cfg, err := parse(nil, io.Discard)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if cfg.StationsRoot != root {
		t.Fatalf("StationsRoot = %q, want %q", cfg.StationsRoot, root)
	}
}

// TestParseEnvOverlaysYAMLLetsEnvWin applies GORADIO_* after the YAML file.
func TestParseEnvOverlaysYAMLLetsEnvWin(t *testing.T) {
	unsetConfigEnv(t)

	dir := t.TempDir()
	path := filepath.Join(dir, "server.yml")
	body := []byte("stations_root: ./from-yaml\nlisten:\n  addr: 10.0.0.1\n  port: 1111\nlog:\n  level: warn\n")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "from-yaml"), 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}

	t.Setenv("GORADIO_LISTEN_PORT", "3333")
	t.Setenv("GORADIO_LOG_LEVEL", "debug")

	cfg, err := parse([]string{"-config", path}, io.Discard)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if cfg.Listen.Addr != "10.0.0.1" {
		t.Fatalf("Listen.Addr = %q, want 10.0.0.1", cfg.Listen.Addr)
	}
	if cfg.Listen.Port != 3333 {
		t.Fatalf("Listen.Port = %d, want 3333", cfg.Listen.Port)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("Log.Level = %q, want debug", cfg.Log.Level)
	}
}

// TestParseConfigPathFromEnv loads YAML from GORADIO_CONFIG.
func TestParseConfigPathFromEnv(t *testing.T) {
	unsetConfigEnv(t)

	dir := t.TempDir()
	root := filepath.Join(dir, "stations")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	path := filepath.Join(dir, "server.yml")
	body := []byte("stations_root: " + root + "\n")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	t.Setenv("GORADIO_CONFIG", path)

	cfg, err := parse(nil, io.Discard)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if cfg.StationsRoot != root {
		t.Fatalf("StationsRoot = %q, want %q", cfg.StationsRoot, root)
	}
}

// TestParseLoadsDefaultConfigYMLFromWorkingDirectory uses $PWD/config.yml
// when -config and GORADIO_CONFIG are omitted.
func TestParseLoadsDefaultConfigYMLFromWorkingDirectory(t *testing.T) {
	unsetConfigEnv(t)

	dir := t.TempDir()
	root := filepath.Join(dir, "stations")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	body := []byte("stations_root: ./stations\nlisten:\n  port: 9999\nlog:\n  level: debug\n")
	if err := os.WriteFile(filepath.Join(dir, DefaultConfigFile), body, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	t.Chdir(dir)

	cfg, err := parse(nil, io.Discard)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if cfg.StationsRoot != root {
		t.Fatalf("StationsRoot = %q, want %q", cfg.StationsRoot, root)
	}
	if cfg.Listen.Port != 9999 {
		t.Fatalf("Listen.Port = %d, want 9999", cfg.Listen.Port)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("Log.Level = %q, want debug", cfg.Log.Level)
	}
}

// TestParseGORADIOConfigOverridesWorkingDirectoryFile prefers an explicit
// GORADIO_CONFIG path over $PWD/config.yml.
func TestParseGORADIOConfigOverridesWorkingDirectoryFile(t *testing.T) {
	unsetConfigEnv(t)

	dir := t.TempDir()
	pwdRoot := filepath.Join(dir, "pwd-stations")
	envRoot := filepath.Join(dir, "env-stations")
	if err := os.Mkdir(pwdRoot, 0o755); err != nil {
		t.Fatalf("Mkdir(pwd) error = %v", err)
	}
	if err := os.Mkdir(envRoot, 0o755); err != nil {
		t.Fatalf("Mkdir(env) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, DefaultConfigFile), []byte("stations_root: ./pwd-stations\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(pwd) error = %v", err)
	}
	envPath := filepath.Join(dir, "from-env.yml")
	if err := os.WriteFile(envPath, []byte("stations_root: ./env-stations\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(env) error = %v", err)
	}
	t.Chdir(dir)
	t.Setenv("GORADIO_CONFIG", envPath)

	cfg, err := parse(nil, io.Discard)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if cfg.StationsRoot != envRoot {
		t.Fatalf("StationsRoot = %q, want %q", cfg.StationsRoot, envRoot)
	}
}

// TestParseConfigFlagWinsOverGORADIOConfig prefers -config over GORADIO_CONFIG.
func TestParseConfigFlagWinsOverGORADIOConfig(t *testing.T) {
	unsetConfigEnv(t)

	dir := t.TempDir()
	fromEnv := filepath.Join(dir, "from-env")
	fromCLI := filepath.Join(dir, "from-cli")
	if err := os.Mkdir(fromEnv, 0o755); err != nil {
		t.Fatalf("Mkdir(env) error = %v", err)
	}
	if err := os.Mkdir(fromCLI, 0o755); err != nil {
		t.Fatalf("Mkdir(cli) error = %v", err)
	}
	envPath := filepath.Join(dir, "env.yml")
	cliPath := filepath.Join(dir, "cli.yml")
	if err := os.WriteFile(envPath, []byte("stations_root: "+fromEnv+"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(env) error = %v", err)
	}
	if err := os.WriteFile(cliPath, []byte("stations_root: "+fromCLI+"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(cli) error = %v", err)
	}
	t.Setenv("GORADIO_CONFIG", envPath)

	cfg, err := parse([]string{"-config", cliPath}, io.Discard)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if cfg.StationsRoot != fromCLI {
		t.Fatalf("StationsRoot = %q, want %q", cfg.StationsRoot, fromCLI)
	}
}

// TestParseRejectsOperationalFlags fails loudly for former listen and log flags.
func TestParseRejectsOperationalFlags(t *testing.T) {
	unsetConfigEnv(t)

	_, err := parse([]string{"-listen-port", "9999"}, io.Discard)
	if err == nil {
		t.Fatal("parse() error = nil, want unknown flag error")
	}
}

// TestParseHelpReturnsNilConfig mirrors the previous -h contract.
func TestParseHelpReturnsNilConfig(t *testing.T) {
	unsetConfigEnv(t)

	cfg, err := parse([]string{"-h"}, io.Discard)
	if err != nil {
		t.Fatalf("parse(-h) error = %v", err)
	}
	if cfg != nil {
		t.Fatalf("parse(-h) cfg = %#v, want nil", cfg)
	}
}

// unsetConfigEnv clears process config inputs that env/v11 would otherwise
// pick up from the caller's environment.
func unsetConfigEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"GORADIO_CONFIG",
		"GORADIO_STATIONS_ROOT",
		"GORADIO_LISTEN_ADDR",
		"GORADIO_LISTEN_PORT",
		"GORADIO_LOG_LEVEL",
		"GORADIO_CORS_ALLOWED_ORIGINS",
		"GORADIO_CORS_ALLOWED_METHODS",
	}
	for _, key := range keys {
		orig, ok := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("Unsetenv(%q) error = %v", key, err)
		}
		t.Cleanup(func() {
			if !ok {
				_ = os.Unsetenv(key)
				return
			}
			_ = os.Setenv(key, orig)
		})
	}
}
