// Package version contains the application version exposed to clients.
package version

// Current is the current goradio application version. Release builds inject
// it from the repository VERSION file with -ldflags -X.
var Current = "development"
