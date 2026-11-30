package station_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// TestEnqueuePluginReplacesFiller drops a not-yet-playing library song when a
// plugin item is ready.
func TestEnqueuePluginReplacesFiller(t *testing.T) {
	q := queue.New(queue.Config{PrevQueueSize: 2, NextQueueSize: 2})
	if err := q.NextSongs.TryWriteOne(&queue.Song{Path: "bed.mp3", Title: "Bed"}); err != nil {
		t.Fatalf("enqueue filler: %v", err)
	}
	pluginSong := &queue.Song{
		Title:  "Show",
		Plugin: true,
	}
	if err := q.EnqueuePlugin(pluginSong); err != nil {
		t.Fatalf("enqueue plugin: %v", err)
	}
	next := q.Snapshot().Next
	if len(next) != 1 || next[0].Title != "Show" {
		t.Fatalf("next = %+v, want the plugin song", next)
	}
}

// TestEnqueuePluginKeepsMetadataAndArtwork keeps the plugin's tags and cover
// when the station would otherwise stamp its own fallback art.
func TestEnqueuePluginKeepsMetadataAndArtwork(t *testing.T) {
	q := queue.New(queue.Config{
		PrevQueueSize:  2,
		NextQueueSize:  2,
		AlwaysFallback: true,
		Artwork: &ffmpeg.Artwork{
			MimeType: "image/png",
			Data:     []byte("station"),
			Width:    8,
			Height:   8,
		},
	})
	cover := &ffmpeg.Artwork{
		MimeType: "image/jpeg",
		Data:     []byte("thumb"),
		Width:    4,
		Height:   4,
	}
	song := &queue.Song{
		Title:    "Show",
		Artist:   "Caleb Hammer",
		Album:    "Financial Audit",
		Genre:    "Talk",
		Year:     2024,
		Plugin:   true,
		Artwork:  cover,
		Filename: "Show",
	}
	if err := q.EnqueuePlugin(song); err != nil {
		t.Fatalf("enqueue plugin: %v", err)
	}
	got := q.PeekNext()
	if got.Title != "Show" || got.Artist != "Caleb Hammer" || got.Album != "Financial Audit" {
		t.Fatalf("tags = %q / %q / %q", got.Title, got.Artist, got.Album)
	}
	if got.Genre != "Talk" || got.Year != 2024 {
		t.Fatalf("genre/year = %q / %d", got.Genre, got.Year)
	}
	if got.Artwork == nil || string(got.Artwork.Data) != "thumb" {
		t.Fatalf("artwork = %+v, want the plugin cover", got.Artwork)
	}
}

// TestEnqueuePluginKeepsItsPlaybackSpeed leaves a plugin tempo in place while
// filler takes the station tempo.
func TestEnqueuePluginKeepsItsPlaybackSpeed(t *testing.T) {
	q := queue.New(queue.Config{
		PrevQueueSize: 2,
		NextQueueSize: 2,
		PlaybackSpeed: 1.1,
	})
	pluginSong := &queue.Song{
		Title:         "Show",
		Plugin:        true,
		PlaybackSpeed: 1.5,
	}
	if err := q.EnqueuePlugin(pluginSong); err != nil {
		t.Fatalf("enqueue plugin: %v", err)
	}
	if got := q.PeekNext(); got == nil || got.PlaybackSpeed != 1.5 {
		t.Fatalf("plugin speed = %+v", got)
	}
	filler := &queue.Song{Path: "bed.mp3", Title: "Bed"}
	if err := q.EnqueueNext(filler); err != nil {
		t.Fatalf("enqueue filler: %v", err)
	}
	next := q.Snapshot().Next
	if len(next) != 2 {
		t.Fatalf("next = %+v", next)
	}
	if next[1].PlaybackSpeed != 1.1 {
		t.Fatalf("filler speed = %v", next[1].PlaybackSpeed)
	}
}

// TestLoadFillerUsesLibraryFile plays a library song when no plugin item is ready.
func TestLoadFillerUsesLibraryFile(t *testing.T) {
	dir := t.TempDir()
	wav := filepath.Join(dir, "bed.wav")
	cmd := exec.Command("ffmpeg", "-y", "-f", "lavfi", "-i", "anullsrc=r=8000:cl=mono", "-t", "1", wav)
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg: %v", err)
	}
	q := queue.New(queue.Config{
		SongDir:       dir,
		NextQueueSize: 4,
		IsAudioFile:   queue.IsAcceptedSongExtension,
	})
	if err := q.LoadFiller(); err != nil {
		t.Fatalf("load filler: %v", err)
	}
	if q.PeekNext() == nil {
		t.Fatal("expected a filler song")
	}
	if q.PeekNext().Plugin {
		t.Fatal("filler should be a library file")
	}
}
