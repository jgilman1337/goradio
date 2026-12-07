package stations_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// TestServePlayingWSUnknownStation returns HTTP 404 before upgrading.
func TestServePlayingWSUnknownStation(t *testing.T) {
	router := chi.NewRouter()
	stationhttp.New(station.NewStore(), nil).RegisterRoutes(router)

	req := httptest.NewRequest(http.MethodGet, "/stations/missing/ws", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

// TestServePlayingWSPushesSnapshotAndUpdates sends an initial snapshot and a song-change update.
func TestServePlayingWSPushesSnapshotAndUpdates(t *testing.T) {
	store := station.NewStore()
	const stationID = "playing-ws-test-station"
	t.Cleanup(func() { store.Remove(stationID) })

	current := newPlayingTestStation(t, stationID)
	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/stations/" + stationID + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	var first stationhttp.PlayingResponse
	if err := conn.ReadJSON(&first); err != nil {
		t.Fatalf("first snapshot: %v", err)
	}
	if first.StationID != stationID || first.Current == nil || first.Current.Title != "Now" {
		t.Fatalf("first snapshot = %+v", first)
	}
	if first.Position == nil || *first.Position != 10000 {
		t.Fatalf("position = %v, want 10000", first.Position)
	}
	if first.SongEpoch == 0 {
		t.Fatal("song_epoch = 0, want Rewind generation")
	}

	current.Queue.SetCurrent(&queue.Song{
		Title:    "NextUp",
		Filename: "nextup.mp3",
		Duration: time.Minute,
	})
	current.Playhead.Rewind(time.Minute)
	current.NotifyPlaying()

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var second stationhttp.PlayingResponse
	if err := conn.ReadJSON(&second); err != nil {
		t.Fatalf("update snapshot: %v", err)
	}
	if second.Current == nil || second.Current.Title != "NextUp" {
		t.Fatalf("update snapshot = %+v", second)
	}
	if second.Current.Duration != time.Minute {
		t.Fatalf("update duration = %s, want 1m", second.Current.Duration)
	}
	if second.SongEpoch <= first.SongEpoch {
		t.Fatalf("song_epoch = %d, want > %d after Rewind", second.SongEpoch, first.SongEpoch)
	}
	if second.Event != string(station.PlayingEventSongEOF) {
		t.Fatalf("event = %q, want %q", second.Event, station.PlayingEventSongEOF)
	}
}

// TestServePlayingWSDoesNotRegisterListener keeps websocket clients off the audio listener count.
func TestServePlayingWSDoesNotRegisterListener(t *testing.T) {
	store := station.NewStore()
	const stationID = "playing-ws-listener-station"
	t.Cleanup(func() { store.Remove(stationID) })

	current := newPlayingTestStation(t, stationID)
	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/stations/" + stationID + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	var got stationhttp.PlayingResponse
	if err := conn.ReadJSON(&got); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if current.Playhead.ListenerCount() != 0 {
		t.Fatalf("listeners = %d, want 0 (ws is metadata only)", current.Playhead.ListenerCount())
	}
	if got.Listeners != 0 {
		t.Fatalf("snapshot listeners = %d, want 0", got.Listeners)
	}
}

// TestSubscribePlayingCoalescesNotifications drops extra wakeups while one is unread.
func TestSubscribePlayingCoalescesNotifications(t *testing.T) {
	current := station.NewStationBuilderWithID("playing-hub-test").Build()
	ch, _, unsub := current.SubscribePlaying()
	t.Cleanup(unsub)

	current.NotifyPlaying()
	current.NotifyPlaying()
	current.NotifyPlaying()

	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("expected a wakeup")
	}
	select {
	case <-ch:
		t.Fatal("extra wakeup was not coalesced")
	case <-time.After(50 * time.Millisecond):
	}
}

// TestNotifyPlayingEventKeepsDistinctReasons queues different events behind one wakeup.
func TestNotifyPlayingEventKeepsDistinctReasons(t *testing.T) {
	current := station.NewStationBuilderWithID("playing-hub-events").Build()
	ch, take, unsub := current.SubscribePlaying()
	t.Cleanup(unsub)

	current.NotifyPlayingEvent(station.PlayingEventPause)
	current.NotifyPlayingEvent(station.PlayingEventQueueUpdate)
	current.NotifyPlayingEvent(station.PlayingEventQueueUpdate)

	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("expected a wakeup")
	}
	got := take()
	if len(got) != 2 || got[0] != station.PlayingEventPause || got[1] != station.PlayingEventQueueUpdate {
		t.Fatalf("events = %v, want pause then one queue_update", got)
	}
}

// TestServePlayingWSCaughtUpRepliesSnapshot answers {"type":"caught_up"} with a fresh snapshot.
func TestServePlayingWSCaughtUpRepliesSnapshot(t *testing.T) {
	store := station.NewStore()
	const stationID = "playing-ws-caught-up-station"
	t.Cleanup(func() { store.Remove(stationID) })

	current := newPlayingTestStation(t, stationID)
	if !store.Add(current) {
		t.Fatal("store rejected test station")
	}

	router := chi.NewRouter()
	stationhttp.New(store, nil).RegisterRoutes(router)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/stations/" + stationID + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	var first stationhttp.PlayingResponse
	if err := conn.ReadJSON(&first); err != nil {
		t.Fatalf("first snapshot: %v", err)
	}

	if err := conn.WriteJSON(map[string]string{"type": "caught_up"}); err != nil {
		t.Fatalf("write caught_up: %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var reply stationhttp.PlayingResponse
	if err := conn.ReadJSON(&reply); err != nil {
		t.Fatalf("caught_up snapshot: %v", err)
	}
	if reply.StationID != stationID || reply.Current == nil || reply.Current.Title != "Now" {
		t.Fatalf("caught_up snapshot = %+v", reply)
	}
	if reply.SongEpoch != first.SongEpoch {
		t.Fatalf("caught_up song_epoch = %d, want %d", reply.SongEpoch, first.SongEpoch)
	}
}

// newPlayingTestStation builds a station with a current song at 10s and one queued track.
func newPlayingTestStation(t *testing.T, stationID string) *station.Station {
	t.Helper()
	current := station.NewStationBuilderWithID(stationID).
		WithPlayheadConfig(player.Config{PauseAfter: 0}).
		Build()
	fallback := &ffmpeg.Artwork{MimeType: "image/jpeg", Width: 512, Height: 512, Data: []byte("cover")}
	current.Queue = queue.New(queue.Config{
		PrevQueueSize: 2,
		NextQueueSize: 2,
		Artwork:       fallback,
	})
	current.Queue.SetCurrent(&queue.Song{
		Title:    "Now",
		Artist:   "Lithu",
		Filename: "now.mp3",
		Duration: 120 * time.Second,
		Silence: &ffmpeg.Silence{
			SilenceStart: time.Second,
			SilenceEnd:   100 * time.Second,
		},
	})
	if err := current.Queue.EnqueueNext(&queue.Song{Title: "Later", Filename: "later.mp3", Duration: time.Minute}); err != nil {
		t.Fatalf("enqueue next: %v", err)
	}
	current.Playhead.Rewind(current.Queue.CurrentSong.PlayableDuration())
	current.Playhead.Seek(10 * time.Second)
	return current
}
