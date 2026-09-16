package stations_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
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

	handler := stationhttp.New(store, nil)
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

// TestServeListenUnknownStreamRejectsMissingMount returns 400 for ?stream=.
func TestServeListenUnknownStreamRejectsMissingMount(t *testing.T) {
	const stationID = "listen-format-test"
	store := station.NewStore()
	store.Remove(stationID)
	t.Cleanup(func() { store.Remove(stationID) })

	current := station.NewStationBuilderWithID(stationID).Build()
	current.Manifest = &station.Manifest{
		ID: stationID,
		AudioStreams: map[string]*station.AudioStream{
			"opus_192": {Name: "opus_192", Default: true},
		},
		AudioStream: &station.AudioStream{Name: "opus_192", Default: true},
	}
	current.Stream = stream.NewHTTPStream(stream.HTTPConfig{BitrateKbps: 128})
	defer current.Stream.Close()
	if !store.Add(current) {
		t.Fatal("failed to add station")
	}

	handler := stationhttp.New(store, nil)
	request := httptest.NewRequest(
		http.MethodGet,
		"/stations/"+stationID+"/listen?stream=nope",
		nil,
	)
	response := httptest.NewRecorder()
	handler.ServeListen(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}
