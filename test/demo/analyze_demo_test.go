package demo_test

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// TestAnalyzeDemoMP3s runs ffmpeg.Analyze on each MP3 under demo/data.
func TestAnalyzeDemoMP3s(t *testing.T) {
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate the test file")
	}
	dataDir := filepath.Join(filepath.Dir(testFile), "..", "..", "demo", "data")

	// Collect fixture MP3s; skip when the demo data directory is empty.
	paths, err := filepath.Glob(filepath.Join(dataDir, "*.mp3"))
	if err != nil {
		t.Fatalf("find demo MP3s: %v", err)
	}
	if len(paths) == 0 {
		t.Skipf("no demo MP3 fixtures found in %s", dataDir)
	}

	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := ffmpeg.Analyze(path, nil)
			if err != nil {
				t.Fatalf("analyze %s: %v", path, err)
			}
			if data.Duration <= 0 {
				t.Fatalf("got invalid duration: %v", data.Duration)
			}

			display := *data
			if data.Artwork != nil {
				artwork := *data.Artwork
				artwork.Data = nil
				display.Artwork = &artwork
			}
			pretty, err := json.MarshalIndent(display, "", "  ")
			if err != nil {
				t.Fatalf("format metadata: %v", err)
			}
			t.Logf("metadata:\n%s", pretty)
			if data.Artwork != nil {
				t.Logf("artwork bytes: %d", len(data.Artwork.Data))
			}
		})
	}
}
