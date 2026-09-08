package player

import "time"

// Clock supplies the current time used to calculate playhead progress.
//
// Implementations can provide deterministic time in tests. Production code
// normally uses the default system clock configured by NewPlayhead.
type Clock interface {
	// Now returns the current time used for playhead progress.
	Now() time.Time
}

// systemClock provides production wall-clock time.
type systemClock struct{}

// Now returns the current wall-clock time.
func (systemClock) Now() time.Time {
	return time.Now()
}
