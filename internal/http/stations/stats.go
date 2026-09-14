package stations

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// icecastServerID is the server_id / VERSION string Icecast and SHOUTcast clients expect.
const icecastServerID = "goradio 1.0.0-indev"

// icecastView is the shared snapshot used by Icecast and SHOUTcast status endpoints.
type icecastView struct {
	// Name is the station display name.
	Name string
	// Description is the station description.
	Description string
	// Genre is the station genre.
	Genre string
	// ListenURL is the absolute URL of GET /listen.
	ListenURL string
	// ContentType is the encoded stream MIME type.
	ContentType string
	// Bitrate is the encoded bitrate in kbps.
	Bitrate int
	// SampleRate is the encoded sample rate in Hz.
	SampleRate int
	// Listeners is the current HTTP /listen client count.
	Listeners int
	// PeakListeners is the high-water mark of concurrent listeners.
	PeakListeners int
	// MaxListeners is advertised capacity; 0 means unlimited.
	MaxListeners int
	// Status is 1 while the playhead is advancing, else 0.
	Status int
	// Artist is the current song artist.
	Artist string
	// SongTitle is the Icecast now-playing title string.
	SongTitle string
	// NextTitle is the first upcoming song title.
	NextTitle string
	// NextTitles is upcoming songs in play order.
	NextTitles []string
	// StreamStart is RFC1123Z time of the current song start.
	StreamStart string
	// StreamStartISO is RFC3339 time of the current song start.
	StreamStartISO string
}

// shoutcastServer is the SHOUTCASTSERVER XML document.
type shoutcastServer struct {
	// XMLName is the root element name required by DNAS clients.
	XMLName xml.Name `xml:"SHOUTCASTSERVER"`
	// StreamStats is populated for /stats.
	StreamStats *shoutcastStreamStats `xml:"STREAMSTATS,omitempty"`
	// NextSongs is populated for /nextsongs.
	NextSongs *shoutcastNextSongs `xml:"NEXTSONGS,omitempty"`
}

// shoutcastStreamStats is the STREAMSTATS child of /stats.
type shoutcastStreamStats struct {
	// CurrentListeners is the current listener count.
	CurrentListeners int `xml:"CURRENTLISTENERS"`
	// PeakListeners is the peak listener count.
	PeakListeners int `xml:"PEAKLISTENERS"`
	// MaxListeners is advertised capacity.
	MaxListeners int `xml:"MAXLISTENERS"`
	// UniqueListeners is treated as the current listener count.
	UniqueListeners int `xml:"UNIQUELISTENERS"`
	// AverageTime is unused and left at zero.
	AverageTime int `xml:"AVERAGETIME"`
	// ServerGenre is the station genre.
	ServerGenre string `xml:"SERVERGENRE"`
	// ServerURL is the listen URL.
	ServerURL string `xml:"SERVERURL"`
	// ServerTitle is the station display name.
	ServerTitle string `xml:"SERVERTITLE"`
	// SongTitle is the current now-playing title.
	SongTitle string `xml:"SONGTITLE"`
	// NextTitle is the next upcoming title.
	NextTitle string `xml:"NEXTTITLE"`
	// SongURL is unused and left empty.
	SongURL string `xml:"SONGURL"`
	// StreamHits is unused and left at zero.
	StreamHits int `xml:"STREAMHITS"`
	// StreamStatus is 1 while playing.
	StreamStatus int `xml:"STREAMSTATUS"`
	// Bitrate is the encoded bitrate in kbps.
	Bitrate int `xml:"BITRATE"`
	// Content is the stream MIME type.
	Content string `xml:"CONTENT"`
	// Version is the advertised server identity.
	Version string `xml:"VERSION"`
}

// shoutcastNextSongs is the NEXTSONGS child of /nextsongs.
type shoutcastNextSongs struct {
	// Songs is the upcoming playlist in play order.
	Songs []shoutcastSong `xml:"SONG"`
}

// shoutcastSong is one upcoming title in /nextsongs.
type shoutcastSong struct {
	// Sequence is the 1-based playlist position.
	Sequence int `xml:"SEQUENCE,attr"`
	// Title is the now-playing style title string.
	Title string `xml:",chardata"`
}

// ServeSevenHTML writes the SHOUTcast 1 / Icecast 7.html status page.
// IcecastMetadataStats parses CURRENTLISTENERS,STREAMSTATUS,PEAKLISTENERS,
// MAXLISTENERS,UNIQUELISTENERS,BITRATE,SONGTITLE from the body.
func (h *Handler) ServeSevenHTML(w http.ResponseWriter, r *http.Request) {
	current, ok := h.stationByID(w, r)
	if !ok {
		// stationByID already wrote 404.
		return
	}
	view := icecastSnapshot(current, r)
	// Commas in titles would break the CSV-like 7.html body.
	title := strings.ReplaceAll(view.SongTitle, ",", " ")
	body := strings.Join([]string{
		strconv.Itoa(view.Listeners),
		strconv.Itoa(view.Status),
		strconv.Itoa(view.PeakListeners),
		strconv.Itoa(view.MaxListeners),
		strconv.Itoa(view.Listeners),
		strconv.Itoa(view.Bitrate),
		title,
	}, ",")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Pragma", "no-cache")
	_, _ = w.Write([]byte("<HTML><meta http-equiv=\"Pragma\" content=\"no-cache\"></head><body>" + body + "</body></html>"))
}

// ServeStatusJSON writes Icecast 2.4+ /status-json.xsl for this mount.
func (h *Handler) ServeStatusJSON(w http.ResponseWriter, r *http.Request) {
	current, ok := h.stationByID(w, r)
	if !ok {
		// stationByID already wrote 404.
		return
	}
	view := icecastSnapshot(current, r)
	payload := map[string]any{
		"icestats": map[string]any{
			"admin":                "",
			"host":                 r.Host,
			"location":             "",
			"server_id":            icecastServerID,
			"server_start":         view.StreamStart,
			"server_start_iso8601": view.StreamStartISO,
			"source": map[string]any{
				"artist":               view.Artist,
				"audio_bitrate":        view.Bitrate * 1000,
				"audio_channels":       2,
				"audio_samplerate":     view.SampleRate,
				"bitrate":              view.Bitrate,
				"genre":                view.Genre,
				"listener_peak":        view.PeakListeners,
				"listeners":            view.Listeners,
				"listenurl":            view.ListenURL,
				"samplerate":           view.SampleRate,
				"server_description":   view.Description,
				"server_name":          view.Name,
				"server_type":          view.ContentType,
				"server_url":           view.ListenURL,
				"stream_start":         view.StreamStart,
				"stream_start_iso8601": view.StreamStartISO,
				"title":                view.SongTitle,
				"yp_currently_playing": view.SongTitle,
				"dummy":                nil,
			},
		},
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		http.Error(w, "failed to encode icestats", http.StatusInternalServerError)
	}
}

// ServeSHOUTcastStats writes SHOUTcast DNAS 2 /stats XML.
func (h *Handler) ServeSHOUTcastStats(w http.ResponseWriter, r *http.Request) {
	current, ok := h.stationByID(w, r)
	if !ok {
		// stationByID already wrote 404.
		return
	}
	view := icecastSnapshot(current, r)
	doc := shoutcastServer{
		StreamStats: &shoutcastStreamStats{
			CurrentListeners: view.Listeners,
			PeakListeners:    view.PeakListeners,
			MaxListeners:     view.MaxListeners,
			UniqueListeners:  view.Listeners,
			ServerGenre:      view.Genre,
			ServerURL:        view.ListenURL,
			ServerTitle:      view.Name,
			SongTitle:        view.SongTitle,
			NextTitle:        view.NextTitle,
			StreamStatus:     view.Status,
			Bitrate:          view.Bitrate,
			Content:          view.ContentType,
			Version:          icecastServerID,
		},
	}
	writeXML(w, doc)
}

// ServeNextSongs writes SHOUTcast DNAS 2 /nextsongs XML.
func (h *Handler) ServeNextSongs(w http.ResponseWriter, r *http.Request) {
	current, ok := h.stationByID(w, r)
	if !ok {
		// stationByID already wrote 404.
		return
	}
	view := icecastSnapshot(current, r)
	songs := make([]shoutcastSong, 0, len(view.NextTitles))
	for i, title := range view.NextTitles {
		songs = append(songs, shoutcastSong{Sequence: i + 1, Title: title})
	}
	writeXML(w, shoutcastServer{NextSongs: &shoutcastNextSongs{Songs: songs}})
}

// stationByID looks up the station in the request path and writes 404 when missing.
func (h *Handler) stationByID(w http.ResponseWriter, r *http.Request) (*station.Station, bool) {
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		// Chi missed the {id} param; parse the path the same way as other handlers.
		stationID = stationIDFromPath(r.URL.Path)
	}
	current, ok := h.store.Get(stationID)
	if !ok || current == nil {
		http.NotFound(w, r)
		return nil, false
	}
	return current, true
}

// icecastSnapshot copies station state into the Icecast/SHOUTcast view.
func icecastSnapshot(current *station.Station, r *http.Request) icecastView {
	streamName := ""
	if r != nil {
		streamName = r.URL.Query().Get(StreamQuery)
	}
	view := icecastView{
		MaxListeners: 0,
		Status:       1,
		ListenURL:    listenURL(r, current.ID, streamName),
	}
	cfg := snapshotAudioStream(current, streamName)
	if current.Manifest != nil {
		view.Name = current.Manifest.DisplayName
		view.Description = current.Manifest.Description
		view.Genre = current.Manifest.Genre
	}
	if cfg != nil {
		view.ContentType = cfg.Format.MimeType()
		view.Bitrate = cfg.Bitrate.Bitrate2Int()
		view.SampleRate = cfg.SampleRate.SampleRate2Int()
		if streamName != "" && cfg.DisplayName != "" && current.Manifest != nil {
			view.Name = current.Manifest.DisplayName + " (" + cfg.DisplayName + ")"
		}
	}
	if streamName != "" {
		if httpStream, ok := current.HTTPStream(streamName); ok {
			view.Listeners = httpStream.ClientCount()
			view.PeakListeners = httpStream.PeakClientCount()
		}
	} else {
		view.Listeners = current.ListenerCount()
		view.PeakListeners = current.PeakListenerCount()
	}
	playing := NewPlayingResponse(current, streamName)
	if !playing.Playing {
		view.Status = 0
	}
	if playing.Current != nil {
		view.Artist = playing.Current.Artist
		view.SongTitle = stream.NowPlayingTitle(playing.Current.Artist, playing.Current.Title)
	}
	for _, track := range playing.Queue.Next {
		title := stream.NowPlayingTitle(track.Artist, track.Title)
		if title == "" {
			continue
		}
		view.NextTitles = append(view.NextTitles, title)
	}
	if len(view.NextTitles) > 0 {
		view.NextTitle = view.NextTitles[0]
	}
	started := playing.ServerTime
	if playing.StartedAt != nil {
		started = *playing.StartedAt
	}
	view.StreamStart = started.UTC().Format(time.RFC1123Z)
	view.StreamStartISO = started.UTC().Format(time.RFC3339)
	return view
}

// snapshotAudioStream is the mount described by stats: ?stream= or default.
func snapshotAudioStream(current *station.Station, formatName string) *station.AudioStream {
	if current == nil || current.Manifest == nil {
		return nil
	}
	if formatName != "" {
		if cfg, ok := current.Manifest.AudioStreamNamed(formatName); ok {
			return cfg
		}
	}
	return current.Manifest.DefaultAudioStream()
}

// listenURL builds the absolute /listen URL for stationID and optional mount.
func listenURL(r *http.Request, stationID, streamName string) string {
	scheme := "http"
	if r != nil {
		if r.TLS != nil {
			scheme = "https"
		}
		if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
			scheme = proto
		}
	}
	host := ""
	if r != nil {
		host = r.Host
	}
	url := scheme + "://" + host + Prefix + "/" + stationID + "/listen"
	if streamName != "" {
		url += "?" + StreamQuery + "=" + streamName
	}
	return url
}

// writeXML writes a SHOUTCASTSERVER document with an XML declaration.
func writeXML(w http.ResponseWriter, doc shoutcastServer) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if _, err := w.Write([]byte(xml.Header)); err != nil {
		return
	}
	if err := xml.NewEncoder(w).Encode(doc); err != nil {
		http.Error(w, "failed to encode shoutcast xml", http.StatusInternalServerError)
	}
}
