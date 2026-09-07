// Package station contains station-level state and lifecycle management.
package station

import (
	"github.com/jgilman1337/goradio/pkg/player"
	cmap "github.com/orcaman/concurrent-map/v2"
)

// Store keeps stations in a concurrency-safe, generic in-memory map.
type Store struct {
	// stations stores *Station values keyed by station ID without any
	// interface{} conversion at the store boundary.
	stations cmap.ConcurrentMap[string, *Station]
}

// NewStore creates an empty station store. Stations are registered explicitly
// through Add and removed through Remove.
func NewStore() *Store {
	return &Store{
		stations: cmap.New[*Station](),
	}
}

// Add adds a station to the store. This function transfers ownership of the
// station to the store and returns true if the station was added successfully.
func (s *Store) Add(station *Station) bool {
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
