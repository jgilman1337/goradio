package player

import (
	"sync"
	"sync/atomic"
)

// Store keeps one in-memory playhead per station.
//
// sync.Map is a good fit here because station playheads are long-lived values
// that are commonly read after being created, while station creation is rare.
type Store struct {
	// config is copied into newly created station playheads.
	config Config
	// items maps station IDs to their shared playheads.
	items sync.Map // map[string]*Playhead
	// count mirrors the number of entries in items for O(1) Len.
	count atomic.Int64
}

// NewStore creates an empty station playhead store. The config is copied for
// each playhead created by Get.
func NewStore(config Config) *Store {
	return &Store{config: config}
}

// Get returns the existing playhead for stationID or creates one.
func (s *Store) Get(stationID string) *Playhead {
	config := s.config
	config.StationID = stationID
	candidate := NewPlayheadWithConfig(config)
	actual, loaded := s.items.LoadOrStore(stationID, candidate)
	if !loaded {
		s.count.Add(1)
		return candidate
	}
	return actual.(*Playhead)
}

// Delete removes a station playhead. A later Get creates a fresh playhead
// using the store's current configuration.
func (s *Store) Delete(stationID string) {
	if _, loaded := s.items.LoadAndDelete(stationID); loaded {
		s.count.Add(-1)
	}
}

// Len returns the number of station playheads held in memory.
func (s *Store) Len() int {
	return int(s.count.Load())
}
