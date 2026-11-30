package plugin

import (
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// TestYouTubeDialsRequireChannelIDs rejects a station that omits channel_ids.
func TestYouTubeDialsRequireChannelIDs(t *testing.T) {
	err := Validate(youtubePluginDir(t), map[string]map[string]any{
		"youtube_rebroadcast": {},
	})
	if err == nil {
		t.Fatal("expected missing channel_ids to fail")
	}
}

// TestYouTubeDialsAcceptSeveralChannels allows a list of channel ids.
func TestYouTubeDialsAcceptSeveralChannels(t *testing.T) {
	err := Validate(youtubePluginDir(t), map[string]map[string]any{
		"youtube_rebroadcast": {
			"channel_ids":             []any{"UCLe_q9axMaeTbjN0hy1Z9xA", "UCsecond"},
			"sponsorblock":            true,
			"sponsorblock_categories": []any{"sponsor", "intro"},
			"oldest":                  "20200101",
			"ready_queue_size":        2,
		},
	})
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
}

// TestYouTubeDialsAllowOmittedOrNilOldest accepts a station with no date bound.
func TestYouTubeDialsAllowOmittedOrNilOldest(t *testing.T) {
	channels := []any{"UCLe_q9axMaeTbjN0hy1Z9xA"}
	omitted := Validate(youtubePluginDir(t), map[string]map[string]any{
		"youtube_rebroadcast": {
			"channel_ids": channels,
		},
	})
	if omitted != nil {
		t.Fatalf("omitted oldest: %v", omitted)
	}
	withNil := Validate(youtubePluginDir(t), map[string]map[string]any{
		"youtube_rebroadcast": {
			"channel_ids": channels,
			"oldest":      nil,
		},
	})
	if withNil != nil {
		t.Fatalf("nil oldest: %v", withNil)
	}
}

// TestYouTubeDialsAcceptPlaybackRate allows 1.25x, a bare number, and an omission.
func TestYouTubeDialsAcceptPlaybackRate(t *testing.T) {
	channels := []any{"UCLe_q9axMaeTbjN0hy1Z9xA"}
	withSuffix := Validate(youtubePluginDir(t), map[string]map[string]any{
		"youtube_rebroadcast": {
			"channel_ids":    channels,
			"playback_speed": "1.25x",
		},
	})
	if withSuffix != nil {
		t.Fatalf("1.25x: %v", withSuffix)
	}
	withNumber := Validate(youtubePluginDir(t), map[string]map[string]any{
		"youtube_rebroadcast": {
			"channel_ids":    channels,
			"playback_speed": 1.5,
		},
	})
	if withNumber != nil {
		t.Fatalf("1.5: %v", withNumber)
	}
	omitted := Validate(youtubePluginDir(t), map[string]map[string]any{
		"youtube_rebroadcast": {
			"channel_ids": channels,
		},
	})
	if omitted != nil {
		t.Fatalf("omitted: %v", omitted)
	}
	invalid := Validate(youtubePluginDir(t), map[string]map[string]any{
		"youtube_rebroadcast": {
			"channel_ids":    channels,
			"playback_speed": "fast",
		},
	})
	if invalid == nil {
		t.Fatal("expected an invalid playback_speed to fail")
	}
}

// TestValidateRejectsWrongDialType reports an int dial given a string.
func TestValidateRejectsWrongDialType(t *testing.T) {
	dir := t.TempDir()
	script := "function dials()\nreturn { { key = \"n\", type = \"int\", required = true } }\nend\n"
	if err := os.WriteFile(filepath.Join(dir, "count.lua"), []byte(script), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	err := Validate(dir, map[string]map[string]any{
		"count": {"n": "two"},
	})
	if err == nil {
		t.Fatal("expected a type error")
	}
}

// TestLuaSubmitBecomesReady plays a fixture command through the host queue.
func TestLuaSubmitBecomesReady(t *testing.T) {
	dir := t.TempDir()
	script := `function dials()
  return {}
end
function run(config)
  goradio.submit({
    id = "fixture",
    title = "Fixture",
    artist = "Test",
    duration_ms = 3000,
    capture = {
      argv = {"ffmpeg", "-f", "lavfi", "-i", "anullsrc=r=8000:cl=stereo", "-t", "3", "-f", "wav", "-"},
      sample_rate = 8000,
    },
  })
  while goradio.running() do
    goradio.sleep(0.2)
  end
end
`
	if err := os.WriteFile(filepath.Join(dir, "fixture.lua"), []byte(script), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	host, err := Open(Config{
		StationID: "fixture",
		Dir:       dir,
		Logger:    slog.Default(),
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	stop := make(chan struct{})
	host.Start(stop)
	defer func() {
		close(stop)
		host.Close()
	}()

	var song *ffmpeg.Metadata
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		song = host.TakeReady()
		if song != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if song == nil {
		t.Fatal("fixture capture did not become ready")
	}
	if song.Title != "Fixture" {
		t.Fatalf("title = %q", song.Title)
	}
	if !song.Plugin {
		t.Fatal("ready song is not marked as a plugin item")
	}
	info, err := os.Stat(song.Path)
	if err != nil || info.Size() == 0 {
		t.Fatalf("ready file: %v", err)
	}
}

// TestOldestCutoffAcceptsDatesAndRelativeAges resolves absolute dates and
// durations such as 1w, 1mo, and 1y to the YYYYMMDD value passed to yt-dlp.
func TestOldestCutoffAcceptsDatesAndRelativeAges(t *testing.T) {
	now := time.Date(2026, 3, 15, 15, 0, 0, 0, time.UTC)
	call := func(value string) (string, error) {
		t.Helper()
		return OldestCutoff(value, now)
	}

	if got, err := call("20200101"); err != nil || got != "20200101" {
		t.Fatalf("YYYYMMDD = %q, %v", got, err)
	}
	if got, err := call("2020-01-01"); err != nil || got != "20200101" {
		t.Fatalf("YYYY-MM-DD = %q, %v", got, err)
	}
	if got, err := call(""); err != nil || got != "" {
		t.Fatalf("empty = %q, %v", got, err)
	}
	if got, err := call("1w"); err != nil || got != now.Add(-7*24*time.Hour).Format("20060102") {
		t.Fatalf("1w = %q, %v", got, err)
	}
	if got, err := call("2d"); err != nil || got != now.Add(-48*time.Hour).Format("20060102") {
		t.Fatalf("2d = %q, %v", got, err)
	}
	if got, err := call("1w2d"); err != nil || got != now.Add(-9*24*time.Hour).Format("20060102") {
		t.Fatalf("1w2d = %q, %v", got, err)
	}
	if got, err := call("1y"); err != nil || got != "20250315" {
		t.Fatalf("1y = %q, %v", got, err)
	}
	if got, err := call("1mo"); err != nil || got != "20260215" {
		t.Fatalf("1mo = %q, %v", got, err)
	}
	if got, err := call("1y2mo"); err != nil || got != "20250115" {
		t.Fatalf("1y2mo = %q, %v", got, err)
	}
	if _, err := call("soon"); err == nil {
		t.Fatal("expected invalid oldest to fail")
	}
}

// youtubePluginDir is the shipped plugins directory at the repository root.
func youtubePluginDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate the test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "plugins")
}
