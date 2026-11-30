package station

import (
	"log/slog"

	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// NewQueueFromManifest creates a queue from a station manifest.
func NewQueueFromManifest(manifest *Manifest, log *slog.Logger) *queue.Queue {
	// A missing manifest still yields a usable empty queue for tests.
	if manifest == nil {
		return queue.New(queue.Config{Logger: log})
	}

	// Queue sizes default to zero when the YAML omitted the queues block.
	prevQueueSize := 0
	nextQueueSize := 0
	if manifest.Queues != nil {
		prevQueueSize = manifest.Queues.PrevQueueSize
		nextQueueSize = manifest.Queues.NextQueueSize
	}

	// Station artwork is the fallback when a song has no embedded cover.
	var artwork *ffmpeg.Artwork
	if manifest.Artwork != nil {
		artwork = &manifest.Artwork.Artwork
	}

	return queue.New(queue.Config{
		SongDir:        manifest.RootDataDir,
		PrevQueueSize:  prevQueueSize,
		NextQueueSize:  nextQueueSize,
		Artwork:        artwork,
		AlwaysFallback: manifest.Artwork != nil && manifest.Artwork.AlwaysFallback,
		IsAudioFile:    queue.IsAcceptedSongExtension,
		StreamMime:     streamMimeFromManifest(manifest),
		StationID:      manifest.ID,
		PlaybackSpeed:  manifest.PlaybackSpeed,
		Logger:         log,
	})
}

// streamMimeFromManifest is the /listen Content-Type listeners receive.
func streamMimeFromManifest(manifest *Manifest) string {
	if manifest == nil {
		return ""
	}
	if stream := manifest.DefaultAudioStream(); stream != nil {
		return stream.Format.MimeType()
	}
	return ""
}
