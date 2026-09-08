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

const icecastServerID = "goradio 1.0.0-indev"

// ServeSevenHTML writes the SHOUTcast 1 / Icecast 7.html status page.
// IcecastMetadataStats parses CURRENTLISTENERS,STREAMSTATUS,PEAKLISTENERS,
// MAXLISTENERS,UNIQUELISTENERS,BITRATE,SONGTITLE from the body.
func (h *Handler) ServeSevenHTML(w http.ResponseWriter, r *http.Request) {
	current, ok := h.stationByID(w, r)
	if !ok {
		return
	}
	view := icecastSnapshot(current, r)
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
		return
	}
	view := icecastSnapshot(current, r)
	songs := make([]shoutcastSong, 0, len(view.NextTitles))
	for i, title := range view.NextTitles {
		songs = append(songs, shoutcastSong{Sequence: i + 1, Title: title})
	}
	writeXML(w, shoutcastServer{NextSongs: &shoutcastNextSongs{Songs: songs}})
}

func (h *Handler) stationByID(w http.ResponseWriter, r *http.Request) (*station.Station, bool) {
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		stationID = stationIDFromPath(r.URL.Path)
	}
	current, ok := h.store.Get(stationID)
	if !ok || current == nil {
		http.NotFound(w, r)
		return nil, false
	}
	return current, true
}

type icecastView struct {
	Name           string
	Description    string
	Genre          string
	ListenURL      string
	ContentType    string
	Bitrate        int
	SampleRate     int
	Listeners      int
	PeakListeners  int
	MaxListeners   int
	Status         int
	Artist         string
	SongTitle      string
	NextTitle      string
	NextTitles     []string
	StreamStart    string
	StreamStartISO string
}

func icecastSnapshot(current *station.Station, r *http.Request) icecastView {
	view := icecastView{
		MaxListeners: 0,
		Status:       1,
		ListenURL:    listenURL(r, current.ID),
	}
	if current.Manifest != nil {
		view.Name = current.Manifest.DisplayName
		view.Description = current.Manifest.Description
		view.Genre = current.Manifest.Genre
		if current.Manifest.AudioStream != nil {
			view.ContentType = current.Manifest.AudioStream.Format.MimeType()
			view.Bitrate = current.Manifest.AudioStream.Bitrate.Bitrate2Int()
			view.SampleRate = current.Manifest.AudioStream.SampleRate.SampleRate2Int()
		}
	}
	if current.Stream != nil {
		view.Listeners = current.Stream.ClientCount()
		view.PeakListeners = current.Stream.PeakClientCount()
	}
	playing := NewPlayingResponse(current)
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

func listenURL(r *http.Request, stationID string) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	}
	return scheme + "://" + r.Host + Prefix + "/" + stationID + "/listen"
}

type shoutcastServer struct {
	XMLName     xml.Name              `xml:"SHOUTCASTSERVER"`
	StreamStats *shoutcastStreamStats `xml:"STREAMSTATS,omitempty"`
	NextSongs   *shoutcastNextSongs   `xml:"NEXTSONGS,omitempty"`
}

type shoutcastStreamStats struct {
	CurrentListeners int    `xml:"CURRENTLISTENERS"`
	PeakListeners    int    `xml:"PEAKLISTENERS"`
	MaxListeners     int    `xml:"MAXLISTENERS"`
	UniqueListeners  int    `xml:"UNIQUELISTENERS"`
	AverageTime      int    `xml:"AVERAGETIME"`
	ServerGenre      string `xml:"SERVERGENRE"`
	ServerURL        string `xml:"SERVERURL"`
	ServerTitle      string `xml:"SERVERTITLE"`
	SongTitle        string `xml:"SONGTITLE"`
	NextTitle        string `xml:"NEXTTITLE"`
	SongURL          string `xml:"SONGURL"`
	StreamHits       int    `xml:"STREAMHITS"`
	StreamStatus     int    `xml:"STREAMSTATUS"`
	Bitrate          int    `xml:"BITRATE"`
	Content          string `xml:"CONTENT"`
	Version          string `xml:"VERSION"`
}

type shoutcastNextSongs struct {
	Songs []shoutcastSong `xml:"SONG"`
}

type shoutcastSong struct {
	Sequence int    `xml:"SEQUENCE,attr"`
	Title    string `xml:",chardata"`
}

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
