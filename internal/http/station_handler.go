package http

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	loggerpkg "github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/stream"
	cmap "github.com/orcaman/concurrent-map/v2"
)

// StationListenHandlerPath is the path for the station audio stream handler.
// The router builder in this package will use this path to build the router.
const StationListenHandlerPath = "/stations/{id}/listen"

// StationInfoHandlerPath is the path for the station manifest handler.
const StationInfoHandlerPath = "/stations/{id}/info"

// StationHandler serves the encoded audio stream for a station selected by ID.
type StationHandler struct {
	store   *station.Store
	logger  *slog.Logger
	streams cmap.ConcurrentMap[string, *stream.HTTPStream]
}

// NewStationHandler creates a new station handler.
func NewStationHandler(store *station.Store, logger *slog.Logger) *StationHandler {
	//If the store is nil, create a new one.
	if store == nil {
		store = station.NewStore()
	}

	//If the logger is nil, use the default logger.
	if logger == nil {
		logger = loggerpkg.Get()
	}

	//Create the station handler.
	return &StationHandler{
		store:   store,
		logger:  logger,
		streams: cmap.New[*stream.HTTPStream](),
	}
}

// Close disconnects all clients from all station streams.
func (h *StationHandler) Close() {
	for item := range h.streams.IterBuffered() {
		item.Val.Close()
		h.streams.Remove(item.Key)
	}
}

// GetStream returns the HTTP stream for stationID, creating it from the
// station's manifest when necessary.
func (h *StationHandler) GetStream(stationID string) (*stream.HTTPStream, bool) {
	//Get the station from the store.
	current, ok := h.store.Get(stationID)

	//If the station is not found or the manifest is nil or the audio stream is nil, return false.
	if !ok || current.Manifest == nil || current.Manifest.AudioStream == nil {
		return nil, false
	}
	if bitrate := current.Manifest.AudioStream.Bitrate.Bitrate2Int(); bitrate <= 0 {
		return nil, false
	}

	// Check the concurrent map for an existing stream before creating a new one.
	if audioStream, ok := h.streams.Get(stationID); ok {
		return audioStream, true
	}

	//Create a new audio stream.
	audioStream := stream.NewHTTPStream(stream.HTTPConfig{
		BitrateKbps: current.Manifest.AudioStream.Bitrate.Bitrate2Int(),
		Headers: map[string]string{
			"Content-Type": current.Manifest.AudioStream.Format.MimeType(), //This is extremely important for the browser to know how to interpret the stream.

			//These headers bust the client caches and force the client to download the streams anew.
			"Connection":    "Close",
			"Cache-Control": "no-cache, no-store",
			"Expires":       "0",
			"Pragma":        "no-cache",

			//This header is used to identify the server to the client.
			"Server": "goradio 1.0.0-indev",
		},
	})

	// Keep only one stream when concurrent requests initialize the station.
	if h.streams.SetIfAbsent(stationID, audioStream) {
		return audioStream, true
	}

	return h.streams.Get(stationID)
}

// Publish sends encoded audio to all clients connected to stationID.
// It returns false when the station is unknown or has no stream configuration.
func (h *StationHandler) Publish(stationID string, audio []byte) bool {
	audioStream, ok := h.GetStream(stationID)
	if !ok {
		return false
	}
	audioStream.Publish(audio)

	return true
}

// RegisterRoutes registers the station stream routes on router.
func (h *StationHandler) RegisterRoutes(router chi.Router) {
	router.Get(StationListenHandlerPath, h.ServeHTTPListen)
	router.Get(StationInfoHandlerPath, h.ServeInfoHTTP)
}

// ServeInfoHTTP writes the station manifest as JSON.
func (h *StationHandler) ServeInfoHTTP(w http.ResponseWriter, r *http.Request) {
	//Get the station ID from the URL.
	stationID := chi.URLParam(r, "id")

	//Get the station from the store.
	current, ok := h.store.Get(stationID)
	if !ok || current == nil || current.Manifest == nil {
		http.NotFound(w, r)
		return
	}

	//Write the station manifest as JSON.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(current.Manifest); err != nil {
		http.Error(w, "failed to encode station manifest", http.StatusInternalServerError)
	}
}

// ServeHTTPListen selects a station by URL ID and streams its audio.
func (h *StationHandler) ServeHTTPListen(w http.ResponseWriter, r *http.Request) {
	//Get the station ID from the URL.
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		stationID = stationIDFromPath(r.URL.Path)
	}

	//Get the station from the store.
	_, ok := h.store.Get(stationID)
	if !ok {
		http.NotFound(w, r)
		return
	}

	//Get the audio stream from the store.
	audioStream, ok := h.GetStream(stationID)
	if !ok {
		http.Error(w, "station stream is not configured", http.StatusServiceUnavailable)
		return
	}

	//Serve the audio stream.
	h.logger.Debug("serving station stream", "station", stationID)
	audioStream.ServeHTTP(w, r)
}

// stationIDFromPath extracts the station ID from a path.
// The path is expected to be of the form /stations/{id}.
// If the path is not of the form /stations/{id}, an empty string is returned.
func stationIDFromPath(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 2 && parts[0] == "stations" {
		return parts[1]
	}
	return ""
}
