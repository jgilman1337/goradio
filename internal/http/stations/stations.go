// Package stations groups HTTP routes under /stations.
package stations

import (
	"log/slog"
	"strings"

	"github.com/go-chi/chi/v5"
	loggerpkg "github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/station"
)

const (
	// Prefix is the common path prefix for station routes.
	Prefix = "/stations"

	// listPattern is the Chi pattern for GET /stations.
	listPattern = "/"

	// infoPattern is the Chi pattern for the station manifest.
	infoPattern = "/{id}/info"

	// listenPattern is the Chi pattern for the audio stream.
	listenPattern = "/{id}/listen"

	// playingPattern is the Chi pattern for now-playing JSON.
	playingPattern = "/{id}/playing"

	// wsPattern is the Chi pattern for now-playing websockets.
	wsPattern = "/{id}/ws"

	// sevenHTMLPattern is the Chi pattern for Icecast 7.html.
	sevenHTMLPattern = "/{id}/7.html"

	// statusJSONPattern is the Chi pattern for Icecast status-json.xsl.
	statusJSONPattern = "/{id}/status-json.xsl"

	// statsPattern is the Chi pattern for SHOUTcast /stats XML.
	statsPattern = "/{id}/stats"

	// nextSongsPattern is the Chi pattern for SHOUTcast /nextsongs XML.
	nextSongsPattern = "/{id}/nextsongs"

	// ListPath is the path for the station list handler.
	ListPath = Prefix

	// InfoPath is the path for the station manifest handler.
	InfoPath = Prefix + infoPattern

	// ListenPath is the path for the station audio stream handler.
	ListenPath = Prefix + listenPattern

	// PlayingPath is the path for the now-playing handler.
	PlayingPath = Prefix + playingPattern

	// WSPath is the path for the now-playing websocket handler.
	WSPath = Prefix + wsPattern
)

// Handler serves HTTP routes under /stations.
type Handler struct {
	// store is the process-wide station registry.
	store *station.Store

	// logger records listen and websocket diagnostics.
	logger *slog.Logger
}

// New creates a handler for the common station routes.
func New(store *station.Store, logger *slog.Logger) *Handler {
	if store == nil {
		store = station.NewStore()
	}
	if logger == nil {
		logger = loggerpkg.Get()
	}

	return &Handler{
		store:  store,
		logger: logger,
	}
}

// Close stops all station workers and disconnects stream clients.
func (h *Handler) Close() {
	for _, current := range h.store.Stations() {
		current.Stop()
	}
}

// RegisterRoutes registers the common station routes on router.
func (h *Handler) RegisterRoutes(router chi.Router) {
	router.Get(ListPath, h.ServeList)
	router.Route(Prefix, func(r chi.Router) {
		r.Get(infoPattern, h.ServeInfo)
		r.Get(playingPattern, h.ServePlaying)
		// Websocket metadata uses GET + Upgrade, same path shape as playing.
		r.Get(wsPattern, h.ServePlayingWS)
		r.Get(listenPattern, h.ServeListen)
		r.Get(sevenHTMLPattern, h.ServeSevenHTML)
		r.Get(statusJSONPattern, h.ServeStatusJSON)
		r.Get(statsPattern, h.ServeSHOUTcastStats)
		r.Get(nextSongsPattern, h.ServeNextSongs)
		r.Get(listPattern, h.ServeList)
	})
}

// stationIDFromPath extracts the station ID from a path.
// The path is expected to be of the form /stations/{id} or /stations/{id}/....
// If the path is not of that form, an empty string is returned.
func stationIDFromPath(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 2 && parts[0] == "stations" {
		return parts[1]
	}
	return ""
}
