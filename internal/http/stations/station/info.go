package station

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/station"
)

// InfoResponse is the JSON body for GET /stations/{id}.
type InfoResponse struct {
	*station.Manifest
	SongCount uint64 `json:"song_count"`
}

// ServeInfo writes the station manifest as JSON.
func (h *Handler) ServeInfo(w http.ResponseWriter, r *http.Request) {
	// Get the station ID from the URL.
	stationID := chi.URLParam(r, "id")

	// Get the station from the store.
	current, ok := h.store.Get(stationID)
	if !ok || current == nil || current.Manifest == nil {
		// Unknown ID or a station that has not loaded a YAML manifest.
		http.NotFound(w, r)
		return
	}

	// Get the song count from the station and build the response object.
	songCount := current.SongCount.Load()
	response := &InfoResponse{
		Manifest:  current.Manifest,
		SongCount: songCount,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		// The client disconnected while the JSON body was flushing.
		http.Error(w, "failed to encode station manifest", http.StatusInternalServerError)
	}
}
