package stations

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// GetStream returns the HTTP stream for stationID when the station is running.
func (h *Handler) GetStream(stationID string) (*stream.HTTPStream, bool) {
	current, ok := h.store.Get(stationID)
	if !ok || current.Stream == nil {
		return nil, false
	}
	return current.Stream, true
}

// Publish sends encoded audio to all clients connected to stationID.
// It returns false when the station is unknown or has no stream configuration.
func (h *Handler) Publish(stationID string, audio []byte) bool {
	audioStream, ok := h.GetStream(stationID)
	if !ok {
		return false
	}
	audioStream.Publish(audio)

	return true
}

// ServeListen selects a station by URL ID and streams its audio.
func (h *Handler) ServeListen(w http.ResponseWriter, r *http.Request) {
	//Get the station ID from the URL.
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		stationID = stationIDFromPath(r.URL.Path)
	}

	//Get the station from the store.
	current, ok := h.store.Get(stationID)
	if !ok {
		http.NotFound(w, r)
		return
	}

	//Get the audio stream from the store.
	audioStream, ok := h.GetStream(stationID)
	if !ok {
		http.Error(w, "station stream is not configured", http.StatusServiceUnavailable)
		return
	}

	current.Playhead.AddListener()
	defer current.Playhead.RemoveListener()

	//Serve the audio stream.
	h.logger.Debug("serving station stream", "station", stationID)
	audioStream.ServeHTTP(w, r)
}
