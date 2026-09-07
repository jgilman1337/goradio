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
func DefaultSilenceParams() *SilenceParams {
	return &SilenceParams{
		Threshold:        "-45dB",
		MinimumSilence:   250 * time.Millisecond,
		SilenceTolerance: 100 * time.Millisecond,
	}
}
