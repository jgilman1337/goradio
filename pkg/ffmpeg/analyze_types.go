package ffmpeg

import "time"

// SilenceParams represents the parameters for silence detection.
type SilenceParams struct {
	// Threshold is the threshold for silence detection.
	Threshold string
	// MinimumSilence is the minimum silence duration.
	MinimumSilence time.Duration
	// SilenceTolerance is the tolerance for silence detection.
	SilenceTolerance time.Duration
}

// DefaultSilenceParams returns the default silence parameters.
//
// The threshold is well below typical mix levels so quiet outros are not
// treated as silence. MinimumSilence ignores brief musical pauses.
func DefaultSilenceParams() *SilenceParams {
	return &SilenceParams{
		Threshold:        "-70dB",
		MinimumSilence:   time.Second,
		SilenceTolerance: 250 * time.Millisecond,
	}
}
