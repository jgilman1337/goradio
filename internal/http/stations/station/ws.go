package station

import (
	"encoding/json"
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
	// wsReadLimit caps client frames. The only client message is a short type.
	wsReadLimit = 1024
	// wsCaughtUp is sent by a listener after its audio HTTP body reaches EOF
	// so the server can reply with a fresh now-playing snapshot.
	wsCaughtUp = "caught_up"
	// wsVoteSkip records one listener's vote to skip the current song.
	wsVoteSkip = "voteskip"
)

// playingUpgrader accepts websocket clients from any origin, matching the
// server's permissive CORS policy for radio UIs hosted off this origin.
var playingUpgrader = websocket.Upgrader{
	CheckOrigin: func(*http.Request) bool { return true },
}

// playingClientMessage is a JSON frame from a now-playing websocket client.
type playingClientMessage struct {
	// Type is the client event name. "caught_up" asks for a fresh snapshot.
	// "voteskip" records one vote toward skipping the current song.
	Type string `json:"type"`
	// Voter identifies the browser casting a voteskip. One voter counts once per song.
	Voter string `json:"voter,omitempty"`
}

// ServePlayingWS upgrades to a websocket and pushes the same now-playing
// snapshot as GET /stations/{id}/playing. The first message is sent on
// connect. Later messages are discrete station events (song change, pause,
// resume, queue change), not a ticking playhead.
//
// After /listen reaches EOF at a song boundary, the client sends
// {"type":"caught_up"} and this handler replies with a fresh snapshot so
// title, artwork, and the clock match the encode they are about to join.
// This connection is not an audio listener and does not start the playhead.
func (h *Handler) ServePlayingWS(w http.ResponseWriter, r *http.Request) {
	// Resolve the station the same way as GET /playing.
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		// Chi missed the {id} param; parse the path the same way as other handlers.
		stationID = stationIDFromPath(r.URL.Path)
	}

	// Fail before upgrading so unknown IDs stay a normal HTTP 404.
	current, ok := h.store.Get(stationID)
	if !ok || current == nil {
		http.NotFound(w, r)
		return
	}

	streamName, err := requestedStreamName(r, current)
	if err != nil {
		http.Error(w, errUnknownStream.Error(), http.StatusBadRequest)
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
	updates, takeEvents, unsub := current.SubscribePlaying()
	defer unsub()

	// Send the same payload GET /playing would, so the UI can render immediately.
	// The connect frame has no event name; hooks fire only for later transitions.
	if err := writePlaying(conn, current, streamName, ""); err != nil {
		// The client left before the first snapshot; skip the write loop.
		return
	}

	// Read in the background so a client close unblocks the write loop.
	// Writes stay on this goroutine; gorilla/websocket allows one writer.
	incoming := make(chan string, 4)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				// A read error is a closed socket or an expired pong deadline.
				return
			}
			var msg playingClientMessage
			if json.Unmarshal(payload, &msg) != nil || msg.Type == "" {
				// Ignore non-JSON and empty type so a noisy client cannot
				// stall the write loop.
				continue
			}
			if msg.Type == wsVoteSkip {
				// Count the vote before waking this socket, so the snapshot
				// written below includes the new tally.
				_, _ = current.VoteSkip(msg.Voter)
			}
			select {
			case incoming <- msg.Type:
				// Hand the event to the write loop; only one writer is allowed.
			default:
				// Drop if the write loop is already handling a client event.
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
		case kind := <-incoming:
			if kind == wsVoteSkip {
				// The vote already updated the station. Push the tally now.
				// The typed station event is delivered on the updates channel.
				if err := writePlaying(conn, current, streamName, ""); err != nil {
					return
				}
				continue
			}
			if kind != wsCaughtUp {
				// Unknown client events are ignored so a future type cannot
				// be treated as speaker EOF.
				continue
			}
			// Speaker-side EOF: reply with the clock as it is now, not the
			// snapshot from when the previous encode started. This refresh
			// has no event name, so clients do not treat it as a new hook.
			if err := writePlaying(conn, current, streamName, ""); err != nil {
				// Write failed; the socket is gone.
				return
			}
		case _, ok := <-updates:
			// Station stopped or this subscriber was removed.
			if !ok {
				return
			}
			// One wakeup can carry several distinct station events.
			for _, event := range takeEvents() {
				if err := writePlaying(conn, current, streamName, event); err != nil {
					// Write failed; the socket is gone.
					return
				}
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
func writePlaying(conn *websocket.Conn, current *station.Station, streamName string, event station.PlayingEvent) error {
	_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	payload := NewPlayingResponse(current)
	payload.Event = string(event)
	return conn.WriteJSON(payload)
}
