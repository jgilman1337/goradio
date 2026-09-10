package stations_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jgilman1337/goradio/internal/http/stations"
	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// TestServeListenIgnoresCORSPreflight verifies OPTIONS requests do not
// register fake listeners in the station stream.
func TestServeListenIgnoresCORSPreflight(t *testing.T) {
	const stationID = "listen-options-test"
	store := station.NewStore()
	store.Remove(stationID)
	t.Cleanup(func() { store.Remove(stationID) })

	current := station.NewStationBuilderWithID(stationID).Build()
	current.Stream = stream.NewHTTPStream(stream.HTTPConfig{BitrateKbps: 128})
	defer current.Stream.Close()
	if !store.Add(current) {
		t.Fatal("failed to add station")
	}

	handler := stations.New(store, nil)
	request := httptest.NewRequest(
		http.MethodOptions,
		"/stations/"+stationID+"/listen",
		nil,
	)
	response := httptest.NewRecorder()

	handler.ServeListen(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS status = %d, want %d", response.Code, http.StatusNoContent)
	}
	if got := current.Stream.ClientCount(); got != 0 {
		t.Fatalf("listener count after OPTIONS = %d, want 0", got)
	}
}
