package stations

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/jgilman1337/goradio/internal/station"
)

// ListResponse is the JSON body for GET /stations.
type ListResponse struct {
	// Stations is every discovered station manifest, sorted by ID.
	Stations []station.Manifest `json:"stations"`
}

// ServeList writes all discovered station manifests as JSON.
func (h *Handler) ServeList(w http.ResponseWriter, _ *http.Request) {
	// Get the station IDs.
	stationIDs := h.store.StationKeys()
	sort.Strings(stationIDs)

	// Get the manifests.
	manifests := make([]station.Manifest, 0, len(stationIDs))
	for _, stationID := range stationIDs {
		current, ok := h.store.Get(stationID)
		if !ok || current == nil || current.Manifest == nil {
			// Skip IDs that raced Stop between StationKeys and Get.
			continue
		}
		manifests = append(manifests, *current.Manifest)
	}

	// Write the response.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(ListResponse{Stations: manifests}); err != nil {
		http.Error(w, "failed to encode station list", http.StatusInternalServerError)
	}
}
