package station_test

import (
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/station"
)

// TestStoreReusesStationPlayheads checks NewStore is a singleton and Add/Get share one Station.
func TestStoreReusesStationPlayheads(t *testing.T) {
	store := station.NewStore()
	if station.NewStore() != store {
		t.Fatal("NewStore returned different singleton instances")
	}

	const stationID = "store-test-main"
	before := store.Len()
	first := station.NewStationBuilderWithID(stationID).
		WithPlayheadConfig(player.Config{PauseAfter: time.Minute}).
		Build()
	t.Cleanup(func() {
		store.Remove(stationID)
	})
	if !store.Add(first) {
		t.Fatal("store rejected the first station")
	}

	got, ok := store.Get(stationID)
	if !ok {
		t.Fatalf("store did not return a station for %s", stationID)
	}
	if got != first || got.ID != stationID {
		t.Fatalf("store returned the wrong station for %s", stationID)
	}
	if got, ok := store.Get(stationID); !ok || got != first {
		t.Fatal("store returned different station for the same ID")
	}
	if got := store.Len(); got != before+1 {
		t.Fatalf("store length = %d, want %d", got, before+1)
	}
	if _, ok := store.Get("secondary"); ok {
		t.Fatal("store returned an unregistered station")
	}
	if got, ok := store.GetPlayhead(stationID); !ok || got != first.Playhead {
		t.Fatal("store returned a different playhead for the same station")
	}
}
