package stations

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/jgilman1337/goradio/internal/station"
)

const (
	// wsWriteTimeout is how long a snapshot or ping may take to flush.
	wsWriteTimeout = 10 * time.Second
	// wsPongWait is how long the server waits for a pong before dropping the client.
	wsPongWait = 60 * time.Second
	// wsPingInterval is how often the server pings to keep the connection alive.
	wsPingInterval = 30 * time.Second
	// wsReadLimit caps unexpected client payloads; this socket is server-to-client.
	wsReadLimit = 1024
)

// playingUpgrader accepts websocket clients from any origin, matching the
// server's permissive CORS policy for radio UIs hosted off this origin.
var playingUpgrader = websocket.Upgrader{
	CheckOrigin: func(*http.Request) bool { return true },
}

// ServePlayingWS upgrades to a websocket and pushes the same now-playing
// snapshot as GET /stations/{id}/playing. The first message is sent on
// connect. Later messages are discrete station events (song change, pause,
// resume, queue change), not a ticking playhead. Clients interpolate from
// started_at / song_epoch while playing is true, then delay that clock by
// their audio buffer so metadata matches the speakers. A new song_epoch is
// a hard resync; later snapshots of the same epoch correct drift. This
// connection is not an audio listener and does not start the playhead.
func (h *Handler) ServePlayingWS(w http.ResponseWriter, r *http.Request) {
	// Resolve the station the same way as GET /playing.
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		stationID = stationIDFromPath(r.URL.Path)
	}

	// Fail before upgrading so unknown IDs stay a normal HTTP 404.
	current, ok := h.store.Get(stationID)
	if !ok || current == nil {
		http.NotFound(w, r)
		return
	}

	// Hijack the HTTP request into a websocket. Upgrade already wrote the
	// handshake response, so later errors can only close the socket.
	conn, err := playingUpgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.Debug("now-playing websocket upgrade failed", "station", stationID, "error", err)
		return
	}
	defer conn.Close()

	// Bound reads and treat a missing pong as a dead client.
	conn.SetReadLimit(wsReadLimit)
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})

	// Subscribe after upgrade so a failed handshake does not leave a hub entry.
	updates, unsub := current.SubscribePlaying()
	defer unsub()

	// Send the same payload GET /playing would, so the UI can render immediately.
	if err := writePlaying(conn, current); err != nil {
		return
	}

	// Read in the background so a client close unblocks the write loop.
	// Incoming data is ignored; this socket is one-way metadata.
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	// Ping keeps NATs and browsers from dropping an idle metadata socket.
	ticker := time.NewTicker(wsPingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			// Server shutdown or client request cancel.
			return
		case <-readDone:
			// Client closed the websocket or the read deadline expired.
			return
		case _, ok := <-updates:
			// Station stopped or this subscriber was removed.
			if !ok {
				return
			}
			// Push a fresh snapshot on song/pause/resume/queue change.
			if err := writePlaying(conn, current); err != nil {
				return
			}
		case <-ticker.C:
			// Keepalive; a failed ping means the client is gone.
			_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// writePlaying encodes the current now-playing snapshot as a JSON text frame.
func writePlaying(conn *websocket.Conn, current *station.Station) error {
	_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	return conn.WriteJSON(NewPlayingResponse(current))
}
