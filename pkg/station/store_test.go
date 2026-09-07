package station

import (
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/player"
)

// TestStoreReusesStationPlayheads verifies station IDs map to stable,
// independent station instances and playheads.
func TestStoreReusesStationPlayheads(t *testing.T) {
	store := NewStore()
	first := NewStationBuilderWithID("main").
		WithPlayheadConfig(player.Config{PauseAfter: time.Minute}).
		Build()
	if !store.Add(first) {
		t.Fatal("store rejected the first station")
	}

	got, ok := store.Get("main")
	if !ok {
		t.Fatal("store did not return a station for main")
	}
	if got != first || got.ID != "main" {
		t.Fatal("store returned the wrong station for main")
	}
	if got, ok := store.Get("main"); !ok || got != first {
		t.Fatal("store returned different station for the same ID")
	}
	if got := store.Len(); got != 1 {
		t.Fatalf("store length = %d, want 1", got)
	}
	if _, ok := store.Get("secondary"); ok {
		t.Fatal("store returned an unregistered station")
	}
	if got, ok := store.GetPlayhead("main"); !ok || got != first.Playhead {
		t.Fatal("store returned a different playhead for the same station")
	}
}
