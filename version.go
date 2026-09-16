package goradio

import (
	"embed"
	"strings"
)

//go:embed VERSION
var fs embed.FS

// Version is the version of the goradio server.
//
// This value is the authoritative server identity. Other packages and HTTP
// responses must read it instead of maintaining a second version string.
var Version string

// init reads the VERSION file and sets the Version variable.
func init() {
	// Load the embedded VERSION file from the module root.
	version, _ := fs.ReadFile("VERSION")
	// Drop surrounding whitespace so HTTP and metadata tags stay compact.
	Version = strings.TrimSpace(string(version))
}
