package station

import (
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// NewQueueFromManifest creates a queue from a station manifest.
func NewQueueFromManifest(manifest *Manifest) *queue.Queue {
	// A missing manifest still yields a usable empty queue for tests.
	if manifest == nil {
		return queue.New(queue.Config{})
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
		SongDir:       manifest.RootDataDir,
		PrevQueueSize: prevQueueSize,
		NextQueueSize: nextQueueSize,
		Artwork:       artwork,
		IsAudioFile:   atypes.IsValidExtension,
		StreamMime:    streamMimeFromManifest(manifest),
	})
}

// streamMimeFromManifest is the /listen Content-Type listeners receive.
func streamMimeFromManifest(manifest *Manifest) string {
	if manifest == nil || manifest.AudioStream == nil {
		return ""
	}
	return manifest.AudioStream.Format.MimeType()
}
