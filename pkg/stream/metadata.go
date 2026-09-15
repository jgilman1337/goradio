package stream

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/version"
)

// Song is the source song metadata used to build listener metadata.
type Song = ffmpeg.Metadata

// ListenerMetadata is the canonical listener-facing metadata set shared by
// ICY, ID3, and Opus serializers.
type ListenerMetadata struct {
	// artwork retains the original bytes for ID3 APIC serialization.
	artwork *ffmpeg.Artwork
	// VendorString identifies the metadata producer.
	VendorString string `mapstructure:"VENDOR_STRING"`
	// Encoder identifies the audio encoder.
	Encoder string `mapstructure:"ENCODER"`
	// Title is the current track title.
	Title string `mapstructure:"TITLE"`
	// Artist is the current track artist.
	Artist string `mapstructure:"ARTIST"`
	// Album is the current track album.
	Album string `mapstructure:"ALBUM"`
	// Genre is the current track genre.
	Genre string `mapstructure:"GENRE"`
	// Date is the release or recording year.
	Date int `mapstructure:"DATE"`
	// TrackNumber is the track number within the album.
	TrackNumber int `mapstructure:"TRACKNUMBER"`
	// Duration is the audible duration in integer milliseconds.
	Duration int64 `mapstructure:"DURATION"`
	// Artwork is the base64-encoded artwork payload.
	Artwork string `mapstructure:"METADATA_BLOCK_PICTURE"`
	// Filename is the source filename.
	Filename string `mapstructure:"FILENAME"`
	// Path is the source path.
	Path string `mapstructure:"PATH"`
	// Position is the current position in integer milliseconds.
	Position int64 `mapstructure:"POSITION"`
}

// NewListenerMetadata builds canonical listener metadata from song metadata.
func NewListenerMetadata(source *ffmpeg.Metadata, positionMS int64) ListenerMetadata {
	metadata := ListenerMetadata{
		VendorString: "goradio/" + version.Current + " ffmpeg/" + ffmpeg.RuntimeVersion(),
		Encoder:      "ffmpeg",
		Position:     positionMS,
	}
	if source == nil {
		return metadata
	}

	metadata.Title = source.Title
	metadata.Artist = source.Artist
	metadata.Album = source.Album
	metadata.Genre = source.Genre
	metadata.Date = source.Year
	metadata.TrackNumber = source.TrackNumber
	metadata.Filename = source.Filename
	metadata.Path = source.Path
	if duration := source.PlayableDuration(); duration > 0 {
		metadata.Duration = duration.Milliseconds()
	}
	if source.Artwork != nil {
		metadata.artwork = source.Artwork
		metadata.Artwork = ffmpeg.MetadataBlockPicture(source.Artwork)
	}
	return metadata
}

// durationText returns the integer duration representation used by text tags.
func (m ListenerMetadata) durationText() string {
	return strconv.FormatInt(m.Duration, 10)
}

// UnmarshalSong replaces listener metadata with values from a source song.
func (m *ListenerMetadata) UnmarshalSong(song *Song) {
	if m == nil {
		return
	}
	*m = NewListenerMetadata(song, m.Position)
}

// MarshalIcy serializes the canonical metadata as a complete ICY payload.
// DURATION stays in ICY so players can show song length; it is sidecar text
// and does not make HTML5 treat /listen as a finite file. TLEN, Xing, and
// OpusTags DURATION stay off the live audio body.
func (m ListenerMetadata) MarshalIcy(firstFrame bool) string {
	fields := m.marshalMap(firstFrame)
	delete(fields, "METADATA_BLOCK_PICTURE")
	keys := metadataKeys(fields)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		value := fields[key]
		parts = append(parts, key+"='"+escapeICYValue(value)+"'")
	}
	if len(parts) == 0 {
		return ""
	}
	return joinICYFields(parts)
}

// MarshalId3 serializes the canonical metadata as an ID3v2 tag.
func (m ListenerMetadata) MarshalId3(firstFrame bool) []byte {
	positionMS := int64(-1)
	if firstFrame {
		positionMS = m.Position
	}
	return EncodeID3v2(m.song(), positionMS)
}

// MarshalOpus serializes canonical metadata into OpusTags KEY=value comments.
// The Ogg codec framing is applied separately by the stream layer.
// DURATION is omitted on the live body the same way live ID3 omits TLEN.
func (m ListenerMetadata) MarshalOpus(firstFrame bool) []string {
	fields := m.marshalMap(firstFrame)
	delete(fields, "METADATA_BLOCK_PICTURE")
	delete(fields, "DURATION")
	keys := metadataKeys(fields)
	comments := make([]string, 0, len(keys))
	for _, key := range keys {
		value := fields[key]
		if key == "StreamTitle" {
			continue
		}
		comments = append(comments, key+"="+fmt.Sprint(value))
	}
	return comments
}

// metadataKeys returns metadata map keys in stable wire order.
func metadataKeys(fields map[string]any) []string {
	return slices.Sorted(maps.Keys(fields))
}

// marshalMap converts canonical metadata into the shared wire-field map.
func (m ListenerMetadata) marshalMap(firstFrame bool) map[string]any {
	fields := map[string]any{}
	_ = mapstructure.Decode(m, &fields)
	if title := NowPlayingTitle(m.Artist, m.Title); title != "" {
		fields["StreamTitle"] = title
	}
	for key, value := range fields {
		if value == nil || value == "" || (value == 0 && key != "POSITION") {
			delete(fields, key)
		}
	}
	if !firstFrame {
		delete(fields, "POSITION")
	}
	return fields
}

// joinICYFields terminates a complete ICY metadata payload.
func joinICYFields(parts []string) string {
	return strings.Join(parts, ";") + ";"
}

// song converts canonical metadata back into the source shape accepted by
// the existing ID3 serializer.
func (m ListenerMetadata) song() *Song {
	return &Song{
		Title:       m.Title,
		Artist:      m.Artist,
		Album:       m.Album,
		Genre:       m.Genre,
		Year:        m.Date,
		TrackNumber: m.TrackNumber,
		Filename:    m.Filename,
		Path:        m.Path,
		Duration:    time.Duration(m.Duration) * time.Millisecond,
		Artwork:     m.artwork,
	}
}
