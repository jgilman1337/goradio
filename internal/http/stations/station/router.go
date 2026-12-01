// Package station serves routes for an individual station.
package station

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/http/middleware"
	stationshttp "github.com/jgilman1337/goradio/internal/http/stations"
	loggerpkg "github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/station"
)

const (
	// Prefix is the common path prefix for station routes.
	Prefix = "/stations"

	// pagePattern is the Chi pattern for the public station page.
	pagePattern = "/{id}"

	// pageSlashPattern is the public station page with a trailing slash.
	pageSlashPattern = "/{id}/"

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

	// downloadPattern is the Chi pattern for downloading the currently playing song.
	downloadPattern = "/{id}/download"

	// voteSkipPattern is the Chi pattern for a listener skip vote.
	voteSkipPattern = "/{id}/voteskip"

	// StreamQuery is the audio_streams map key on /listen, /playing, and stats.
	StreamQuery = "stream"

	// DownloadPath is the path for the currently playing song download handler.
	DownloadPath = Prefix + downloadPattern

	// InfoPath is the path for the station manifest handler.
	InfoPath = Prefix + infoPattern

	// ListenPath is the path for the station audio stream handler.
	ListenPath = Prefix + listenPattern

	// PlayingPath is the path for the now-playing handler.
	PlayingPath = Prefix + playingPattern

	// WSPath is the path for the now-playing websocket handler.
	WSPath = Prefix + wsPattern
)

// errUnknownStream is returned when ?stream= does not match an audio_streams key.
var errUnknownStream = errors.New("unknown stream")

// Handler serves HTTP routes under /stations.
type Handler struct {
	// store is the process-wide station registry.
	store *station.Store

	// logger records listen and websocket diagnostics.
	logger *slog.Logger

	// static serves station UI files with shared path validation.
	static *middleware.StaticHandler
}

// New creates a handler for individual station routes.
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
		static: middleware.NewStaticHandler(logger),
	}
}

// Close stops all station workers and disconnects stream clients.
func (h *Handler) Close() {
	for _, current := range h.store.Stations() {
		current.Stop()
	}
}

// RegisterRoutes registers individual station routes on router.
func (h *Handler) RegisterRoutes(router chi.Router) {
	router.Get(PlayerPath, ServePlayer)
	router.Get(PlayerPath+"/", ServePlayer)
	router.Route(Prefix, func(r chi.Router) {
		// Chi mounts this group on /stations, which replaces an exact route
		// registered on the parent router. The public list has to live here.
		r.Get("/", stationshttp.New(h.store).ServeList)
		r.Get(pagePattern, h.ServePage)
		r.Get(pageSlashPattern, h.ServePage)
		r.Get(stationPlayerPath, h.ServeStationPlayer)
		r.Get(stationPlayerPath+"/", h.ServeStationPlayer)
		r.Get(stationPlayerFilesPath, h.ServeStationPlayerFile)
		r.Get(infoPattern, h.ServeInfo)
		r.Get(playingPattern, h.ServePlaying)
		// Websocket metadata uses GET + Upgrade, same path shape as playing.
		r.Get(wsPattern, h.ServePlayingWS)
		r.Get(listenPattern, h.ServeListen)
		r.Get(sevenHTMLPattern, h.ServeSevenHTML)
		r.Get(statusJSONPattern, h.ServeStatusJSON)
		r.Get(statsPattern, h.ServeSHOUTcastStats)
		r.Get(nextSongsPattern, h.ServeNextSongs)
		r.Get(downloadPattern, h.ServeDownloadSong)
		r.Post(voteSkipPattern, h.ServeVoteSkip)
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

// requestedStreamName returns the ?stream= mount key. An omitted key selects
// the manifest default, or the first audio_streams map entry when none is
// marked default. An unknown key is an error.
func requestedStreamName(r *http.Request, current *station.Station) (string, error) {
	name := ""
	if r != nil {
		name = r.URL.Query().Get(StreamQuery)
	}
	if name == "" {
		if current != nil && current.Manifest != nil {
			return current.Manifest.DefaultStreamName(), nil
		}
		return "", nil
	}
	if current == nil || current.Manifest == nil {
		return "", errUnknownStream
	}
	if _, ok := current.Manifest.AudioStreamNamed(name); !ok {
		return "", errUnknownStream
	}
	return name, nil
}
