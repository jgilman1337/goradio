package station

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/http/pages"
)

// ServePage writes the public page for one station.
// Unknown stations are not found. The page itself loads the manifest from
// GET /stations/{id}/info.
func (h *Handler) ServePage(writer http.ResponseWriter, request *http.Request) {
	// Read the station id from the URL.
	stationID := chi.URLParam(request, "id")

	// Look up the station that owns this page.
	current, ok := h.store.Get(stationID)
	// Unknown ids and stations without a manifest have no public page.
	if !ok || current == nil || current.Manifest == nil {
		http.NotFound(writer, request)
		return
	}

	// Serve the embedded station document. Unlisted stations stay reachable
	// by this direct address.
	pages.ServeStationPage(writer, request)
}
