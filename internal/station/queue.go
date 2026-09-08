package station

import (
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// NewQueueFromManifest creates a queue from a station manifest.
func NewQueueFromManifest(manifest *Manifest) *queue.Queue {
	if manifest == nil {
		return queue.New(queue.Config{})
	}

	prevQueueSize := 0
	nextQueueSize := 0
	if manifest.Queues != nil {
		prevQueueSize = manifest.Queues.PrevQueueSize
		nextQueueSize = manifest.Queues.NextQueueSize
	}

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
	})
}
