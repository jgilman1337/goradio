// Package stations serves the station listing endpoint.
package stations

import (
	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/station"
)

const (
	// Prefix is the common path prefix for station routes.
	Prefix = "/stations"

	// ListPath is the path for the station list handler.
	ListPath = Prefix
)

// Handler serves the station listing route.
type Handler struct {
	// store is the process-wide station registry.
	store *station.Store
}

// New creates a handler for the station listing route.
func New(store *station.Store) *Handler {
	if store == nil {
		store = station.NewStore()
	}

	return &Handler{store: store}
}

// RegisterRoutes registers the station listing route on router.
func (h *Handler) RegisterRoutes(router chi.Router) {
	router.Get(ListPath, h.ServeList)
}
