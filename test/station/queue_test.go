package station_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/test/fixture"
)

// TestRequiredLibrarySize is one playhead slot plus the next-queue length.
func TestRequiredLibrarySize(t *testing.T) {
	if got := queue.RequiredLibrarySize(10); got != 11 {
		t.Fatalf("RequiredLibrarySize(10) = %d, want 11", got)
	}
	if got := queue.RequiredLibrarySize(0); got != 1 {
		t.Fatalf("RequiredLibrarySize(0) = %d, want 1", got)
	}
	if got := queue.RequiredLibrarySize(-3); got != 1 {
		t.Fatalf("RequiredLibrarySize(-3) = %d, want 1", got)
	}
}

// TestPickSongPathAvoidsPlayheadAndNext picks a path that is not current or next.
func TestPickSongPathAvoidsPlayheadAndNext(t *testing.T) {
	q := queue.New(queue.Config{PrevQueueSize: 2, NextQueueSize: 2})
	q.CurrentSong = &queue.Song{Path: "current.mp3"}
	q.NextSongs.TryWriteOne(&queue.Song{Path: "next.mp3"})
	q.PrevSongs.TryWriteOne(&queue.Song{Path: "prev.mp3"})

	path, err := q.PickSongPath([]string{
		"current.mp3",
		"next.mp3",
		"fresh.mp3",
	})
	if err != nil {
		t.Fatalf("PickSongPath: %v", err)
	}
	if path != "fresh.mp3" {
		t.Fatalf("picked %q, want fresh.mp3", path)
	}
}

// TestPickSongPathErrorsWhenLibraryTooSmall refuses a library that cannot
// fill the playhead and next queue without a repeat.
func TestPickSongPathErrorsWhenLibraryTooSmall(t *testing.T) {
	q := queue.New(queue.Config{PrevQueueSize: 10, NextQueueSize: 10})
	q.CurrentSong = &queue.Song{Path: "only.mp3"}

	_, err := q.PickSongPath([]string{"only.mp3"})
	if !errors.Is(err, queue.ErrTooFewSongs) {
		t.Fatalf("PickSongPath() = %v, want ErrTooFewSongs", err)
	}
}

// TestPickSongPathRefusesPlayheadAndNext never returns a path already playing
// or queued, when the library is large enough for a full next queue.
func TestPickSongPathRefusesPlayheadAndNext(t *testing.T) {
	q := queue.New(queue.Config{PrevQueueSize: 2, NextQueueSize: 2})
	q.CurrentSong = &queue.Song{Path: "now.mp3"}
	if err := q.NextSongs.TryWriteOne(&queue.Song{Path: "queued.mp3"}); err != nil {
		t.Fatalf("enqueue next: %v", err)
	}

	library := []string{"now.mp3", "queued.mp3", "other.mp3"}
	for i := 0; i < 32; i++ {
		path, err := q.PickSongPath(library)
		if err != nil {
			t.Fatalf("PickSongPath: %v", err)
		}
		if path != "other.mp3" {
			t.Fatalf("picked %q, want other.mp3 (not playhead or next)", path)
		}
	}
}

// TestReconcileLibraryDropsMissingQueuedSongs removes next-queue entries whose
// files disappeared since the last scan.
func TestReconcileLibraryDropsMissingQueuedSongs(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "keep.mp3")
	gone := filepath.Join(dir, "gone.mp3")
	extra := filepath.Join(dir, "extra.mp3")
	fourth := filepath.Join(dir, "fourth.mp3")
	for _, path := range []string{keep, gone, extra, fourth} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	q := queue.New(queue.Config{
		SongDir:       dir,
		PrevQueueSize: 2,
		NextQueueSize: 2,
		IsAudioFile:   func(ext string) bool { return ext == ".mp3" },
	})
	if err := q.EnqueueNext(&queue.Song{Path: gone, Title: "Gone"}); err != nil {
		t.Fatalf("enqueue gone: %v", err)
	}
	if err := q.EnqueueNext(&queue.Song{Path: keep, Title: "Keep"}); err != nil {
		t.Fatalf("enqueue keep: %v", err)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatalf("remove gone: %v", err)
	}

	dropped, err := q.ReconcileLibrary()
	if err != nil {
		t.Fatalf("ReconcileLibrary: %v", err)
	}
	if !dropped {
		t.Fatal("expected a missing next-queue song to be dropped")
	}
	snap := q.Snapshot()
	if len(snap.Next) != 1 || snap.Next[0].Path != keep {
		t.Fatalf("next = %+v, want only keep.mp3", snap.Next)
	}
}

// TestLoadNextErrorsWhenLibraryTooSmall scans the directory and refuses to
// enqueue when unique files cannot fill the playhead and next queue.
func TestLoadNextErrorsWhenLibraryTooSmall(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.mp3"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.mp3"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write b: %v", err)
	}

	q := queue.New(queue.Config{
		SongDir:       dir,
		PrevQueueSize: 1,
		NextQueueSize: 10,
		IsAudioFile:   func(ext string) bool { return ext == ".mp3" },
	})
	if err := q.LoadNext(); !errors.Is(err, queue.ErrTooFewSongs) {
		t.Fatalf("LoadNext() = %v, want ErrTooFewSongs", err)
	}
}

// TestPlayRotatesSongs moves the current song to prev when advancing at song end.
func TestPlayRotatesSongs(t *testing.T) {
	q := queue.New(queue.Config{
		SongDir:       t.TempDir(),
		PrevQueueSize: 2,
		NextQueueSize: 2,
	})
	first := &queue.Song{Path: "first.mp3", Duration: time.Minute}
	second := &queue.Song{Path: "second.mp3", Duration: 2 * time.Minute}
	q.NextSongs.TryWriteOne(first)
	q.NextSongs.TryWriteOne(second)

	playhead := player.NewPlayheadWithConfig(player.Config{PauseAfter: -1})
	if err := q.Play(playhead); !errors.Is(err, queue.ErrNoSongs) {
		t.Fatalf("Play() = %v, want ErrNoSongs from replenishing next queue", err)
	}

	if q.CurrentSong != first {
		t.Fatalf("current song = %v, want first", q.CurrentSong)
	}
	if playhead.TotalLength() != time.Minute {
		t.Fatalf("playhead length = %s, want 1m", playhead.TotalLength())
	}
	if !q.PrevSongs.IsEmpty() {
		t.Fatal("previous queue should be empty after first play")
	}

	playhead.Seek(time.Minute)
	if advanced, err := q.AdvanceAtSongEnd(playhead); err != nil || !advanced {
		t.Fatalf("AdvanceAtSongEnd() = (%t, %v), want (true, nil)", advanced, err)
	}
	if q.CurrentSong != second {
		t.Fatalf("current song = %v, want second", q.CurrentSong)
	}
	if playhead.CommittedPosition() != 0 {
		t.Fatalf("position = %s, want 0 after the next song starts", playhead.CommittedPosition())
	}
	if q.PrevSongs.Length() != 1 {
		t.Fatalf("previous queue length = %d, want 1", q.PrevSongs.Length())
	}
}

// TestSkipFailedSongGoesToPrev marks a broken current song failed and still advances.
func TestSkipFailedSongGoesToPrev(t *testing.T) {
	q := queue.New(queue.Config{
		SongDir:       t.TempDir(),
		PrevQueueSize: 2,
		NextQueueSize: 2,
	})
	broken := &queue.Song{Path: "missing.mp3", Title: "Broken", Duration: time.Minute}
	next := &queue.Song{Path: "ok.mp3", Title: "OK", Duration: time.Minute}
	q.SetCurrent(broken)
	if err := q.EnqueueNext(next); err != nil {
		t.Fatalf("enqueue next: %v", err)
	}

	playhead := player.NewPlayheadWithConfig(player.Config{PauseAfter: -1})
	marked := q.MarkCurrentFailed()
	if marked == nil || !marked.PlaybackFailed {
		t.Fatal("current song should be marked failed")
	}
	if advanced, err := q.AdvanceAtSongEnd(playhead); err != nil || !advanced {
		t.Fatalf("AdvanceAtSongEnd() = (%t, %v), want (true, nil)", advanced, err)
	}
	if q.CurrentSong != next {
		t.Fatalf("current song = %+v, want next", q.CurrentSong)
	}
	if q.PrevSongs.Length() != 1 {
		t.Fatalf("previous queue length = %d, want 1", q.PrevSongs.Length())
	}
	prev := q.Snapshot().Previous[0]
	if prev.Title != "Broken" || !prev.PlaybackFailed {
		t.Fatalf("previous = %+v, want failed Broken", prev)
	}
}

// TestRetireCurrentToPrevWhenNoNext retires a failed current song when next is empty.
func TestRetireCurrentToPrevWhenNoNext(t *testing.T) {
	q := queue.New(queue.Config{PrevQueueSize: 2, NextQueueSize: 1})
	q.SetCurrent(&queue.Song{Path: "gone.flac", Title: "Gone"})
	q.MarkCurrentFailed()
	if _, err := q.AdvanceAtSongEnd(nil); !errors.Is(err, queue.ErrNoNextSong) {
		t.Fatalf("AdvanceAtSongEnd() = %v, want ErrNoNextSong", err)
	}
	if err := q.RetireCurrentToPrev(); err != nil {
		t.Fatalf("RetireCurrentToPrev: %v", err)
	}
	if q.HasCurrentSong() {
		t.Fatal("current should be empty after retire")
	}
	prev := q.Snapshot().Previous[0]
	if prev.Title != "Gone" || !prev.PlaybackFailed {
		t.Fatalf("previous = %+v, want failed Gone", prev)
	}
}

// TestPlayRewindsToPlayableDuration rewinds using silence-trimmed audible length.
func TestPlayRewindsToPlayableDuration(t *testing.T) {
	q := queue.New(queue.Config{
		SongDir:       t.TempDir(),
		PrevQueueSize: 1,
		NextQueueSize: 1,
	})
	q.NextSongs.TryWriteOne(&queue.Song{
		Path:     "outro.mp3",
		Duration: time.Minute,
		Silence: &ffmpeg.Silence{
			SilenceEnd: 50 * time.Second,
		},
	})

	playhead := player.NewPlayheadWithConfig(player.Config{PauseAfter: -1})
	if err := q.Play(playhead); !errors.Is(err, queue.ErrNoSongs) {
		t.Fatalf("Play() = %v, want ErrNoSongs from replenishing next queue", err)
	}
	if playhead.TotalLength() != 50*time.Second {
		t.Fatalf("playhead length = %s, want 50s", playhead.TotalLength())
	}
}

// TestQueueSnapshotOrdersHistoryAndUpcoming returns newest-first prev and play-order next.
func TestQueueSnapshotOrdersHistoryAndUpcoming(t *testing.T) {
	q := queue.New(queue.Config{PrevQueueSize: 2, NextQueueSize: 2})
	current := &queue.Song{Path: "now.mp3", Title: "Now"}
	older := &queue.Song{Path: "older.mp3", Title: "Older"}
	newer := &queue.Song{Path: "newer.mp3", Title: "Newer"}
	firstNext := &queue.Song{Path: "next1.mp3", Title: "Next1"}
	secondNext := &queue.Song{Path: "next2.mp3", Title: "Next2"}

	q.CurrentSong = current
	q.PrevSongs.TryWriteOne(older)
	q.PrevSongs.TryWriteOne(newer)
	q.NextSongs.TryWriteOne(firstNext)
	q.NextSongs.TryWriteOne(secondNext)

	snap := q.Snapshot()
	if snap.Current != current {
		t.Fatal("snapshot current is not the playing song")
	}
	if len(snap.Previous) != 2 || snap.Previous[0] != newer || snap.Previous[1] != older {
		t.Fatalf("previous = %v, want newest first", titles(snap.Previous))
	}
	if len(snap.Next) != 2 || snap.Next[0] != firstNext || snap.Next[1] != secondNext {
		t.Fatalf("next = %v, want play order", titles(snap.Next))
	}
}

// TestEnqueueAppliesFallbackArtwork stamps station cover and filename metadata defaults.
func TestEnqueueAppliesFallbackArtwork(t *testing.T) {
	fallback := &ffmpeg.Artwork{MimeType: "image/png", Width: 320, Height: 180, Data: []byte("png")}
	q := queue.New(queue.Config{
		PrevQueueSize: 1,
		NextQueueSize: 1,
		Artwork:       fallback,
	})

	q.SetCurrent(&queue.Song{Path: "now.mp3"})
	if err := q.EnqueueNext(&queue.Song{Path: "next.mp3"}); err != nil {
		t.Fatalf("EnqueueNext: %v", err)
	}

	if q.CurrentSong.Artwork == nil || q.CurrentSong.Artwork.MimeType != "image/png" {
		t.Fatalf("current artwork = %+v, want fallback", q.CurrentSong.Artwork)
	}
	if string(q.CurrentSong.Artwork.Data) != "png" {
		t.Fatalf("current artwork.data = %q, want fallback bytes", q.CurrentSong.Artwork.Data)
	}
	next, err := q.NextSongs.TryReadOne()
	if err != nil {
		t.Fatalf("read next: %v", err)
	}
	if next.Artwork == nil || next.Artwork.Width != 320 || next.Artwork.Height != 180 {
		t.Fatalf("next artwork = %+v, want fallback dimensions", next.Artwork)
	}
	if string(next.Artwork.Data) != "png" {
		t.Fatalf("next artwork.data = %q, want fallback bytes", next.Artwork.Data)
	}

	if q.CurrentSong.Artist != "Unknown Artist" {
		t.Fatalf("current artist = %q, want Unknown Artist", q.CurrentSong.Artist)
	}
	if q.CurrentSong.Title != "now" {
		t.Fatalf("current title = %q, want filename without extension", q.CurrentSong.Title)
	}
	if q.CurrentSong.Album != "Unknown Album" || q.CurrentSong.Genre != "unknown" {
		t.Fatalf("current album/genre = %q / %q", q.CurrentSong.Album, q.CurrentSong.Genre)
	}
	if q.CurrentSong.Year != 0 || q.CurrentSong.TrackNumber != 0 {
		t.Fatalf("current year/track = %d / %d, want 0", q.CurrentSong.Year, q.CurrentSong.TrackNumber)
	}
	if next.Artist != "Unknown Artist" {
		t.Fatalf("next artist = %q, want Unknown Artist", next.Artist)
	}
	if next.Path != "next.mp3" {
		t.Fatalf("next path = %q, want filename stamped as path", next.Path)
	}

	tagged := &queue.Song{
		Path:        "tagged.mp3",
		Artist:      "Lithu",
		Album:       "Hits",
		Genre:       "folk",
		Year:        2004,
		TrackNumber: 3,
	}
	q.SetCurrent(tagged)
	if q.CurrentSong.Artist != "Lithu" || q.CurrentSong.Album != "Hits" ||
		q.CurrentSong.Genre != "folk" || q.CurrentSong.Year != 2004 || q.CurrentSong.TrackNumber != 3 {
		t.Fatalf("tagged metadata was replaced: %+v", q.CurrentSong)
	}

	blank := &queue.Song{Path: "blank title.mp3", Title: "  "}
	q.SetCurrent(blank)
	if q.CurrentSong.Title != "blank title" {
		t.Fatalf("whitespace title = %q, want filename", q.CurrentSong.Title)
	}

	orphan := &queue.Song{Title: "No File"}
	q.SetCurrent(orphan)
	if q.CurrentSong.Artist != "Unknown Artist" {
		t.Fatalf("orphan artist = %q, want Unknown Artist", q.CurrentSong.Artist)
	}

	embedded := &queue.Song{
		Path:    "cover.mp3",
		Artwork: &ffmpeg.Artwork{MimeType: "image/jpeg", Width: 100, Height: 100, Data: []byte{1}},
	}
	q.SetCurrent(embedded)
	if q.CurrentSong.Artwork.MimeType != "image/jpeg" || q.CurrentSong.Artwork.Width != 100 {
		t.Fatalf("embedded artwork was replaced: %+v", q.CurrentSong.Artwork)
	}
	if len(q.CurrentSong.Artwork.Data) != 1 || q.CurrentSong.Artwork.Data[0] != 1 {
		t.Fatalf("embedded artwork.data = %v, want song bytes", q.CurrentSong.Artwork.Data)
	}
}

// TestEnqueueAlwaysFallbackArtwork replaces embedded cover art with station art.
func TestEnqueueAlwaysFallbackArtwork(t *testing.T) {
	fallback := &ffmpeg.Artwork{MimeType: "image/png", Width: 320, Height: 180, Data: []byte("png")}
	q := queue.New(queue.Config{
		PrevQueueSize:  1,
		NextQueueSize:  1,
		Artwork:        fallback,
		AlwaysFallback: true,
	})

	q.SetCurrent(&queue.Song{
		Path:    "embedded.mp3",
		Artwork: &ffmpeg.Artwork{MimeType: "image/jpeg", Width: 100, Height: 100, Data: []byte("jpeg")},
	})

	if q.CurrentSong.Artwork == nil || q.CurrentSong.Artwork.MimeType != "image/png" {
		t.Fatalf("current artwork = %+v, want fallback", q.CurrentSong.Artwork)
	}
	if string(q.CurrentSong.Artwork.Data) != "png" {
		t.Fatalf("current artwork.data = %q, want fallback bytes", q.CurrentSong.Artwork.Data)
	}
}

// TestEnqueueStampsBasenameAndStationMime keeps Path as the library file and
// Filename as its base name, and sets mime_type from the station stream.
func TestEnqueueStampsBasenameAndStationMime(t *testing.T) {
	q := queue.New(queue.Config{
		PrevQueueSize: 1,
		NextQueueSize: 1,
		StreamMime:    "audio/ogg",
	})
	const libraryPath = "/music/album/track.mp3"
	q.SetCurrent(&queue.Song{
		Path:     libraryPath,
		Filename: libraryPath,
		MimeType: "audio/mpeg",
	})
	if q.CurrentSong.Path != libraryPath {
		t.Fatalf("path = %q", q.CurrentSong.Path)
	}
	if q.CurrentSong.Filename != "track.mp3" {
		t.Fatalf("filename = %q, want track.mp3", q.CurrentSong.Filename)
	}
	if q.CurrentSong.MimeType != "audio/ogg" {
		t.Fatalf("mime_type = %q, want audio/ogg", q.CurrentSong.MimeType)
	}
}

// TestLoadNextResolvesSongMetadata loads a fixture track with duration, silence, and art.
func TestLoadNextResolvesSongMetadata(t *testing.T) {
	sourceMP3 := fixture.RequireMP3(t)
	stationDir := t.TempDir()

	fallbackSrc := testDataPath(t, "fallback.jpg")
	fallbackBytes, err := os.ReadFile(fallbackSrc)
	if err != nil {
		t.Fatalf("read fallback fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stationDir, "fallback.jpg"), fallbackBytes, 0o600); err != nil {
		t.Fatalf("write fallback: %v", err)
	}

	libraryMP3 := filepath.Join(stationDir, "track.mp3")
	if src, err := os.ReadFile(sourceMP3); err != nil {
		t.Fatalf("read fixture mp3: %v", err)
	} else if err := os.WriteFile(libraryMP3, src, 0o600); err != nil {
		t.Fatalf("write library mp3: %v", err)
	}

	manifestPath := filepath.Join(stationDir, "station.goradio.yml")
	manifestYAML := []byte(`id: resolve-metadata
root_data_dir: .
artwork:
  fallback_path: ./fallback.jpg
  width: 512
  height: 512
audio_stream: {}
`)
	if err := os.WriteFile(manifestPath, manifestYAML, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	manifest, err := station.LoadManifestFromYaml(manifestPath)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}

	q := station.NewQueueFromManifest(manifest, nil)
	if err := q.LoadNext(); err != nil {
		t.Fatalf("load next song: %v", err)
	}

	if q.NextSongs.IsEmpty() {
		t.Fatal("expected next queue to contain a song")
	}

	song, err := q.NextSongs.TryReadOne()
	if err != nil {
		t.Fatalf("read next song: %v", err)
	}
	if song.Duration <= 0 {
		t.Fatalf("expected resolved duration, got %v", song.Duration)
	}
	if song.Silence == nil {
		t.Fatal("expected silence metadata to be resolved")
	}
	if song.Artwork == nil || len(song.Artwork.Data) == 0 {
		t.Fatal("expected embedded artwork to be resolved")
	}
	if song.Artwork.Width != manifest.Artwork.Width || song.Artwork.Height != manifest.Artwork.Height {
		t.Fatalf("artwork dimensions = %dx%d, want %dx%d",
			song.Artwork.Width, song.Artwork.Height,
			manifest.Artwork.Width, manifest.Artwork.Height)
	}
	if song.Path == "" || song.Filename == "" || song.Filename == song.Path {
		t.Fatalf("path/filename = %q / %q, want distinct path and basename", song.Path, song.Filename)
	}
	if song.Filename != filepath.Base(song.Path) {
		t.Fatalf("filename = %q, want %q", song.Filename, filepath.Base(song.Path))
	}
	wantMime := manifest.AudioStream.Format.MimeType()
	if song.MimeType != wantMime {
		t.Fatalf("mime_type = %q, want station %q", song.MimeType, wantMime)
	}
}

// titles returns the Title of each song for assertion messages.
func titles(songs []*queue.Song) []string {
	out := make([]string, len(songs))
	for i, song := range songs {
		out[i] = song.Title
	}
	return out
}
