// Package station contains station-level state and lifecycle management.
//
// A Station owns its playback state and track metadata, including the current
// track and completed-track history. That metadata is separate from the live
// encoded audio transport in pkg/stream: stream queues are short-lived,
// per-client delivery buffers, while station history is a track-oriented
// circular history with its own retention policy.
//
// Each station has one output format. The default is MP3 at 192 kbps and
// 44100 Hz; a manifest may choose AAC or Opus and another listed bitrate.
// The station encoder produces that stream once, and HTTP fans the bytes out
// to N clients rather than encoding separately for every listener.
package station

import (
	"sync"

	"github.com/jgilman1337/goradio/internal/player"
	cmap "github.com/orcaman/concurrent-map/v2"
)

var (
	// storeOnce initializes the process-wide station store exactly once.
	storeOnce sync.Once

	// storeInstance is the singleton store shared by every caller of NewStore.
	storeInstance *Store
)

// Store keeps stations in a concurrency-safe, generic in-memory map.
// Using a mutex in store is not necessary; the concurrent-map library is already thread-safe.
type Store struct {
	// stations stores *Station values keyed by station ID without any
	// interface{} conversion at the store boundary.
	stations cmap.ConcurrentMap[string, *Station]
}

// NewStore returns the process-wide station store. The store is initialized
// lazily and is shared by every caller.
func NewStore() *Store {
	// Build the empty concurrent map on first use so tests and main share it.
	storeOnce.Do(func() {
		storeInstance = &Store{
			stations: cmap.New[*Station](),
		}
	})
	return storeInstance
}

// Add adds a station to the store. This function transfers ownership of the
// station to the store and returns true if the station was added successfully.
func (s *Store) Add(station *Station) bool {
	// Nil stations are never stored; callers treat false as a failed insert.
	if station == nil {
		return false
	}
	return s.stations.SetIfAbsent(station.ID, station)
}

// Get returns the station registered under stationID.
func (s *Store) Get(stationID string) (*Station, bool) {
	return s.stations.Get(stationID)
}

// GetPlayhead returns the playhead for stationID.
func (s *Store) GetPlayhead(stationID string) (*player.Playhead, bool) {
	// Look up the station first so a missing ID is distinct from a nil playhead.
	station, ok := s.Get(stationID)
	if !ok {
		return nil, false
	}
	return station.Playhead, true
}

// Has returns true if the store contains a station with stationID.
func (s *Store) Has(stationID string) bool {
	return s.stations.Has(stationID)
}

// Len returns the number of stations held in memory.
func (s *Store) Len() int {
	return s.stations.Count()
}

// Remove removes a station from the store.
func (s *Store) Remove(stationID string) {
	s.stations.Remove(stationID)
}

// Stations returns a map of station ID to station.
func (s *Store) Stations() map[string]*Station {
	return s.stations.Items()
}

// StationKeys returns a list of all station IDs in the store.
func (s *Store) StationKeys() []string {
	return s.stations.Keys()
}
