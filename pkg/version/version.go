// Package version contains the application version exposed to clients.
package version

import goradio "github.com/jgilman1337/goradio"

// Current is the goradio version advertised to stream clients.
//
// It always mirrors goradio.Version, the authoritative server version.
var Current string

// init copies the authoritative server version after the root package loads.
func init() {
	// goradio.Version is populated from the embedded VERSION file first.
	Current = goradio.Version
}
