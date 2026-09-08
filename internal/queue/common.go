package queue

import (
	"crypto/rand"
	"errors"
	"math/big"
	"path/filepath"
	"strings"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/imagemagick"
)

const (
	// recentSongRatio is the library-size multiple of each queue that must
	// be met before recently played paths are excluded from the next pick.
	recentSongRatio = 1.25

	// unknownArtist is stamped when a song has no artist tag or filename.
	unknownArtist = "Unknown Artist"
	// unknownAlbum is stamped when a song has no album tag.
	unknownAlbum = "Unknown Album"
	// unknownGenre is stamped when a song has no genre tag.
	unknownGenre = "unknown"
)

var (
	// ErrNoSongs is returned when the station data directory has no playable songs.
	ErrNoSongs = errors.New("station: no songs available")
)

// Song is a wrapper around the ffmpeg.Metadata type.
// The FFmpeg library in use is 1 layer deep, and is not intended to be used directly.
type Song = ffmpeg.Metadata

// finalizeSong stamps station fallback cover and listener-facing metadata
// defaults at first contact with the queue. Call this at every enqueue
// boundary so HTTP can copy the song as-is.
func (q *Queue) finalizeSong(song *Song) {
	if song == nil {
		return
	}
	// Stamp cover first so metadata defaults cannot observe a nil Artwork
	// that is about to be replaced by station fallback.
	q.ensureArtwork(song)
	ensureMetadata(song)
}

// ensureArtwork copies station fallback onto a song that has no art.
// LoadNext already runs resolveArtwork through ImageMagick. This path is
// for songs stuffed into the queue without Analyze (tests and SetCurrent).
func (q *Queue) ensureArtwork(song *Song) {
	if q == nil || song == nil || hasArtwork(song.Artwork) || !hasArtwork(q.artwork) {
		return
	}
	// Copy the struct so a later mutation of song.Artwork cannot change
	// the station fallback. The pixel slice is still shared.
	art := *q.artwork
	song.Artwork = &art
}

// ShouldExcludeRecent reports whether recently queued songs should be avoided
// when picking the next track.
func ShouldExcludeRecent(songCount int, prevQueueSize int, nextQueueSize int) bool {
	if songCount == 0 {
		// An empty library has nothing to exclude.
		return false
	}
	// Both queues must be small enough relative to the library; otherwise
	// exclusion would leave too few (or zero) candidates.
	return float64(songCount) >= recentSongRatio*float64(prevQueueSize) &&
		float64(songCount) >= recentSongRatio*float64(nextQueueSize)
}

// hasArtwork reports whether art can be shown to a listener: either pixel
// data or at least a MIME type from station fallback.
func hasArtwork(art *ffmpeg.Artwork) bool {
	return art != nil && (len(art.Data) > 0 || art.MimeType != "")
}

// ensureMetadata fills missing tags so every queued song has title, artist,
// album, genre, year, track number, and Path. Title and artist prefer the
// filename when those tags are empty; artist then falls back to "Unknown Artist".
// Path and Filename are mirrored if only one is set so HTTP can copy Path.
// Idempotent so Play can move a song from next to current without changing
// already-stamped values.
func ensureMetadata(song *Song) {
	if song == nil {
		return
	}
	// Mirror Path and Filename so HTTP can copy Path regardless of which
	// field Analyze or tests populated.
	if song.Path == "" {
		song.Path = song.Filename
	}
	if song.Filename == "" {
		song.Filename = song.Path
	}
	if missing(song.Title) {
		if name := songFilename(song); name != "" {
			title := strings.TrimSuffix(name, filepath.Ext(name))
			if title == "" {
				// Keep the full name when stripping the extension left nothing.
				title = name
			}
			song.Title = title
		}
	}
	if missing(song.Artist) {
		if name := songFilename(song); name != "" {
			song.Artist = name
		} else {
			song.Artist = unknownArtist
		}
	}
	if missing(song.Album) {
		song.Album = unknownAlbum
	}
	if missing(song.Genre) {
		song.Genre = unknownGenre
	}
	if song.Year < 0 {
		song.Year = 0
	}
	if song.TrackNumber < 0 {
		song.TrackNumber = 0
	}
}

// missing reports whether a metadata string is empty or only whitespace.
func missing(value string) bool {
	return strings.TrimSpace(value) == ""
}

// randomIndex returns a random index for a list of songs.
func randomIndex(count int) (int, error) {
	if count <= 0 {
		return 0, errors.New("station: cannot pick from an empty list")
	}
	if count == 1 {
		// Avoid a crypto read when the only valid index is 0.
		return 0, nil
	}

	value, err := rand.Int(rand.Reader, big.NewInt(int64(count)))
	if err != nil {
		return 0, err
	}
	return int(value.Int64()), nil
}

// resolveArtwork resolves the artwork for a song.
func resolveArtwork(source *ffmpeg.Artwork, fallback *ffmpeg.Artwork) (*ffmpeg.Artwork, error) {
	if fallback == nil {
		// No station cover to convert into; keep embedded art as Analyze left it.
		return source, nil
	}

	format, err := imagemagick.FormatFromMimeType(fallback.MimeType)
	if err != nil {
		return nil, err
	}

	var input []byte
	switch {
	case source != nil && len(source.Data) > 0:
		input = source.Data
	case len(fallback.Data) > 0:
		input = fallback.Data
	default:
		return nil, errors.New("station: no artwork source available")
	}

	converted, err := imagemagick.ConvertBytes(input, format, fallback.Width, fallback.Height)
	if err != nil {
		return nil, err
	}

	return &ffmpeg.Artwork{
		Data:     converted,
		MimeType: format.MimeType(),
		Width:    fallback.Width,
		Height:   fallback.Height,
	}, nil
}

// resolveSong resolves the metadata for a song.
func resolveSong(path string, artwork *ffmpeg.Artwork) (*Song, error) {
	song, err := ffmpeg.Analyze(path, nil)
	if err != nil {
		return nil, err
	}

	song.Path = path
	if song.Filename == "" {
		// Analyze sometimes omits Filename; HTTP and exclusion maps use Path.
		song.Filename = path
	}

	song.Artwork, err = resolveArtwork(song.Artwork, artwork)
	if err != nil {
		return nil, err
	}

	return song, nil
}

// songFilename is the base name listeners see when a song has no artist tag.
func songFilename(song *Song) string {
	if song == nil {
		return ""
	}
	if song.Filename != "" {
		return filepath.Base(song.Filename)
	}
	if song.Path != "" {
		return filepath.Base(song.Path)
	}
	return ""
}

// songPath returns the path of a song.
func songPath(song *Song) string {
	if song == nil {
		return ""
	}
	if song.Path != "" {
		return song.Path
	}
	// Tests sometimes set only Filename; treat it as the identity path.
	return song.Filename
}
