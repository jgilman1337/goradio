package stations

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// ServeInfo writes the station manifest as JSON.
func (h *Handler) ServeInfo(w http.ResponseWriter, r *http.Request) {
	// Get the station ID from the URL.
	stationID := chi.URLParam(r, "id")

	current, ok := h.store.Get(stationID)
	if !ok || current == nil || current.Manifest == nil {
		// Unknown ID or a station that has not loaded a YAML manifest.
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(current.Manifest); err != nil {
		// The client disconnected while the JSON body was flushing.
		http.Error(w, "failed to encode station manifest", http.StatusInternalServerError)
	}
}
