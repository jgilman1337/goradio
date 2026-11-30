package stations

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/jgilman1337/goradio/internal/http/pages"
	"github.com/jgilman1337/goradio/internal/station"
)

// ListResponse is the JSON body for GET /stations.
type ListResponse struct {
	// Stations is every discovered station manifest, sorted by ID.
	Stations map[string]station.Manifest `json:"stations"`
}

// ServeList writes the public station list.
// Browsers that ask for HTML receive the station list page. Other clients
// receive the discovered manifests that are not unlisted, as JSON.
func (h *Handler) ServeList(w http.ResponseWriter, r *http.Request) {
	// A browser navigation asks for HTML. API clients ask for JSON or send no preference.
	if prefersHTML(r) {
		pages.ServeStations(w, r)
		return
	}

	// Get the station IDs.
	stationIDs := h.store.StationKeys()
	sort.Strings(stationIDs)

	// Get the manifests.
	manifests := make(map[string]station.Manifest, len(stationIDs))
	for _, stationID := range stationIDs {
		current, ok := h.store.Get(stationID)
		// Skip IDs of nil stations, those without a manifest, or those with a manifest but without an ID.
		if !ok || current == nil || current.Manifest == nil || current.Manifest.ID == "" {
			continue
		}
		// Additionally, skip stations that are unlisted.
		if current.Manifest.Unlisted {
			continue
		}

		manifests[current.Manifest.ID] = *current.Manifest
	}

	// Write the response.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(ListResponse{Stations: manifests}); err != nil {
		http.Error(w, "failed to encode station list", http.StatusInternalServerError)
	}
}

// prefersHTML reports whether the client wants the station list page.
func prefersHTML(r *http.Request) bool {
	// Missing and wildcard Accept values stay on the JSON listing.
	accept := r.Header.Get("Accept")
	if accept == "" || accept == "*/*" {
		return false
	}

	// An explicit JSON request wins when both types are listed.
	if strings.Contains(accept, "application/json") {
		return false
	}

	// Browser page loads advertise text/html.
	return strings.Contains(accept, "text/html")
}
