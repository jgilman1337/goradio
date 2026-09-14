package stations

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// GetStream returns the default HTTP stream for stationID when the station is running.
func (h *Handler) GetStream(stationID string) (*stream.HTTPStream, bool) {
	return h.GetNamedStream(stationID, "")
}

// GetNamedStream returns the mount named stream, or the default mount when
// stream is empty.
func (h *Handler) GetNamedStream(stationID, streamName string) (*stream.HTTPStream, bool) {
	current, ok := h.store.Get(stationID)
	if !ok {
		return nil, false
	}
	return current.HTTPStream(streamName)
}

// Publish sends encoded audio to all clients connected to stationID's default mount.
// It returns false when the station is unknown or has no stream configuration.
func (h *Handler) Publish(stationID string, audio []byte) bool {
	audioStream, ok := h.GetStream(stationID)
	if !ok {
		// Publish is a no-op when the station is missing or not streaming.
		return false
	}
	audioStream.Publish(audio)

	return true
}

// ServeListen selects a station by URL ID and streams the requested mount.
func (h *Handler) ServeListen(w http.ResponseWriter, r *http.Request) {
	// CORS preflight requests must never become audio listeners.
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Get the station ID from the URL.
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		// Chi missed the {id} param; parse the path the same way as other handlers.
		stationID = stationIDFromPath(r.URL.Path)
	}

	current, ok := h.store.Get(stationID)
	if !ok {
		http.NotFound(w, r)
		return
	}

	streamName, err := requestedStreamName(r, current)
	if err != nil {
		http.Error(w, errUnknownStream.Error(), http.StatusBadRequest)
		return
	}

	audioStream, ok := current.HTTPStream(streamName)
	if !ok {
		// The station exists but workers have not attached an HTTP stream yet.
		http.Error(w, "station stream is not configured", http.StatusServiceUnavailable)
		return
	}

	h.logger.Debug("serving station stream", "station", stationID, "stream", streamName)
	audioStream.ServeHTTP(w, r)
}
