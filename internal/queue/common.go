package queue

import (
	"crypto/rand"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/imagemagick"
)

const (
	// unknownArtist is stamped when a song has no artist tag or filename.
	unknownArtist = "Unknown Artist"
	// unknownAlbum is stamped when a song has no album tag.
	unknownAlbum = "Unknown Album"
	// unknownGenre is stamped when a song has no genre tag.
	unknownGenre = "unknown"
)

var (
	// AcceptedSongExtensions is a map of accepted song extensions by the queue discovery process.
	// These are not the same formats that are allowed to be streamed, hence why the list is bigger.
	AcceptedSongExtensions = map[string]struct{}{
		"aac":  {},
		"flac": {},
		"m4a":  {},
		"mp3":  {},
		"ogg":  {},
		"opus": {},
		"wav":  {},
		"wma":  {},
	}

	// ErrNoSongs is returned when the station data directory has no playable songs.
	ErrNoSongs = errors.New("station: no songs available")
	// ErrTooFewSongs is returned when the library cannot fill the playhead
	// and the next queue without repeating a path.
	ErrTooFewSongs = errors.New("station: not enough songs to fill the playhead and next queue")
)

// IsRetryableLibraryError is true when workers should wait EmptyLibraryRetry
// instead of logging an error on every poll.
func IsRetryableLibraryError(err error) bool {
	if err == nil {
		return false
	}
	// Empty and undersized libraries are polled again after EmptyLibraryRetry.
	if errors.Is(err, ErrNoSongs) || errors.Is(err, ErrTooFewSongs) {
		return true
	}
	return errors.Is(err, os.ErrPermission)
}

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
	// Filler and library tracks use the station rate. A plugin item keeps the
	// tempo its script submitted, so the two can differ.
	if !song.Plugin && q.playbackSpeed > 0 {
		song.PlaybackSpeed = q.playbackSpeed
	}
	if q.streamMime != "" {
		// Listeners hear the station codec, not the library file container.
		song.MimeType = q.streamMime
	}
}

// ensureArtwork copies station fallback onto a song that has no art.
// LoadNext already runs resolveArtwork through ImageMagick. This path is
// for songs stuffed into the queue without Analyze (tests and SetCurrent).
func (q *Queue) ensureArtwork(song *Song) {
	if q == nil || song == nil {
		return
	}
	// A plugin supplies its own cover. Station fallback must not replace it.
	if song.Plugin && hasArtwork(song.Artwork) {
		return
	}
	if !q.alwaysFallback && hasArtwork(song.Artwork) {
		return
	}
	if !hasArtwork(q.artwork) {
		if q.alwaysFallback {
			song.Artwork = nil
		}
		return
	}
	// Copy the struct so a later mutation of song.Artwork cannot change
	// the station fallback. The pixel slice is still shared.
	art := *q.artwork
	song.Artwork = &art
}

// hasArtwork reports whether art can be shown to a listener: either pixel
// data or at least a MIME type from station fallback.
func hasArtwork(art *ffmpeg.Artwork) bool {
	return art != nil && (len(art.Data) > 0 || art.MimeType != "")
}

// ensureMetadata fills missing tags so every queued song has title, artist,
// album, genre, year, track number, and Path. Title and artist prefer the
// filename when those tags are empty. "Artist - Title.ext" filenames are
// split on the first " - "; otherwise artist falls back to "Unknown Artist".
// Path is the full filesystem path. Filename is only the base name so HTTP
// never repeats Path. Path and Filename are filled from whichever is set.
func ensureMetadata(song *Song) {
	if song == nil {
		return
	}
	if song.Path == "" {
		song.Path = song.Filename
	}
	if name := songFilename(song); name != "" {
		song.Filename = name
	}
	filenameArtist, filenameTitle := metadataFromFilename(songFilename(song))
	if missing(song.Title) {
		if filenameTitle != "" {
			song.Title = filenameTitle
		}
	}
	if missing(song.Artist) {
		if filenameArtist != "" {
			song.Artist = filenameArtist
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

// metadataFromFilename derives listener-facing title and artist from a
// filename when ID tags are missing. "Artist - Title.ext" is split on the
// first " - ". Track-number prefixes like "07. " are stripped from titles.
func metadataFromFilename(name string) (artist, title string) {
	if name == "" {
		return "", ""
	}
	// Drop the extension before parsing artist/title tokens.
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" {
		base = name
	}
	// Split "Artist - Title" filenames on the first separator.
	parts := strings.SplitN(base, " - ", 2)
	if len(parts) == 2 {
		parsedArtist := strings.TrimSpace(parts[0])
		parsedTitle := strings.TrimSpace(parts[1])
		if parsedArtist != "" && parsedTitle != "" {
			return parsedArtist, parsedTitle
		}
	}
	return "", stripTrackNumberPrefix(base)
}

// stripTrackNumberPrefix removes a leading track-number prefix such as "07. ".
func stripTrackNumberPrefix(value string) string {
	dot := strings.Index(value, ". ")
	if dot < 0 || dot > 3 {
		return value
	}
	prefix := value[:dot]
	for _, char := range prefix {
		if char < '0' || char > '9' {
			return value
		}
	}
	return strings.TrimSpace(value[dot+2:])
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
func resolveArtwork(source *ffmpeg.Artwork, fallback *ffmpeg.Artwork, alwaysFallback bool) (*ffmpeg.Artwork, error) {
	if fallback == nil {
		// No station cover exists; keep embedded art unless it is explicitly disabled.
		if alwaysFallback {
			return nil, nil
		}
		return source, nil
	}

	format, err := imagemagick.FormatFromMimeType(fallback.MimeType)
	if err != nil {
		return nil, err
	}

	var input []byte
	switch {
	case !alwaysFallback && source != nil && len(source.Data) > 0:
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
func resolveSong(path string, artwork *ffmpeg.Artwork, alwaysFallback bool) (*Song, error) {
	song, err := ffmpeg.Analyze(path, nil)
	if err != nil {
		return nil, err
	}

	song.Path = path
	song.Filename = filepath.Base(path)

	song.Artwork, err = resolveArtwork(song.Artwork, artwork, alwaysFallback)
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

// IsAcceptedSongExtension reports whether ext is a library file the queue
// will discover. ext may be ".mp3" or "mp3"; matching is case-insensitive.
func IsAcceptedSongExtension(ext string) bool {
	if ext == "" {
		return false
	}
	ext = strings.ToLower(ext)
	if after, ok := strings.CutPrefix(ext, "."); ok {
		ext = after
	}
	_, ok := AcceptedSongExtensions[ext]
	return ok
}

// RequiredLibrarySize is how many unique files a station needs: one on the
// playhead plus a full next queue with no repeats.
func RequiredLibrarySize(nextQueueSize int) int {
	if nextQueueSize < 0 {
		// Negative YAML values are treated as an empty next queue.
		nextQueueSize = 0
	}
	return nextQueueSize + 1
}
