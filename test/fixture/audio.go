// Package fixture supplies optional on-disk inputs for integration tests.
// Tests skip when fixtures are missing instead of reading from demo/.
package fixture

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// RequireMP3 returns an MP3 path for tests that need real audio. It checks
// GORADIO_TEST_MP3 first, then any *.mp3 under test/test_data/audio. The test
// is skipped when no file is available.
func RequireMP3(t *testing.T) string {
	t.Helper()

	if path := os.Getenv("GORADIO_TEST_MP3"); path != "" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("GORADIO_TEST_MP3 %q: %v", path, err)
		}
		if info.IsDir() {
			t.Fatalf("GORADIO_TEST_MP3 %q is a directory", path)
		}
		return path
	}

	root, err := moduleRoot()
	if err != nil {
		t.Fatalf("module root: %v", err)
	}

	audioRoot := filepath.Join(root, "test", "test_data", "audio")
	found, err := firstMP3Under(audioRoot)
	if err != nil {
		t.Fatalf("search %s: %v", audioRoot, err)
	}
	if found == "" {
		t.Skip("no MP3 fixture: add test/test_data/audio/*.mp3 or set GORADIO_TEST_MP3")
	}
	return found
}

// moduleRoot is the directory that contains go.mod.
func moduleRoot() (string, error) {
	file, ok := runtimeCallerFile()
	if !ok {
		return "", errors.New("could not locate fixture package")
	}

	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("go.mod not found")
		}
		dir = parent
	}
}

// firstMP3Under returns the first *.mp3 under root, or "" when none exist.
func firstMP3Under(root string) (string, error) {
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	if !info.IsDir() {
		return "", nil
	}

	var found string
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".mp3") && found == "" {
			found = path
		}
		return nil
	})
	return found, err
}