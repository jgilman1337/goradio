package http

import (
	"encoding/json"
	stdhttp "net/http"

	goradio "github.com/jgilman1337/goradio"
)

const (
	// VersionPath is the URL for the server version JSON endpoint.
	VersionPath = "/version"
)

// VersionResponse is the JSON body returned by GET /version.
type VersionResponse struct {
	// Version is the running goradio server version.
	Version string `json:"version"`
}

// ServeVersion writes the authoritative server version as JSON.
func ServeVersion(writer stdhttp.ResponseWriter, request *stdhttp.Request) {
	// Advertise JSON so browsers and the Svelte player can parse the body.
	writer.Header().Set("Content-Type", "application/json")
	response := VersionResponse{
		Version: goradio.Version,
	}
	// Encode the version payload for the caller.
	if err := json.NewEncoder(writer).Encode(response); err != nil {
		// The client disconnected while the JSON body was flushing.
		stdhttp.Error(writer, "failed to encode version", stdhttp.StatusInternalServerError)
	}
}
