package http

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/station"
)

// StationListHandlerPath is the path for the station list handler.
const StationListHandlerPath = "/stations"

type StationListResponse struct {
	Stations []station.Manifest `json:"stations"`
}

// StationListHandler serves the list of stations.
type StationListHandler struct {
	store *station.Store
}

// NewStationListHandler creates a new station list handler.
func NewStationListHandler(store *station.Store) *StationListHandler {
	//If the store is nil, create a new one.
	if store == nil {
		store = station.NewStore()
	}

	//Create the station list handler.
	return &StationListHandler{store: store}
}

// RegisterRoutes registers the station list routes on router.
func (h *StationListHandler) RegisterRoutes(router chi.Router) {
	router.Get(StationListHandlerPath, h.GetStationList)
}

// GetStationList writes all discovered station manifests as JSON.
func (h *StationListHandler) GetStationList(w http.ResponseWriter, _ *http.Request) {
	// Get the station IDs.
	stationIDs := h.store.StationKeys()
	sort.Strings(stationIDs)

	// Get the manifests.
	manifests := make([]station.Manifest, 0, len(stationIDs))
	for _, stationID := range stationIDs {
		current, ok := h.store.Get(stationID)
		if !ok || current == nil || current.Manifest == nil {
			continue
		}
		manifests = append(manifests, *current.Manifest)
	}

	// Write the response.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(StationListResponse{Stations: manifests}); err != nil {
		http.Error(w, "failed to encode station list", http.StatusInternalServerError)
	}
}
