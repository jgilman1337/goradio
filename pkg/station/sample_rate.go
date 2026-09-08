package station

import "fmt"

//go:generate go tool go-enum --marshal --sql --forceupper --mustparse --values --names --no-iota

// ENUM(44100, 48000)
type SampleRate string

// DefaultSampleRate is the default sample rate for a station.
const DefaultSampleRate = SampleRate44100

// SampleRate2Int converts a SampleRate to an integer.
func (s SampleRate) SampleRate2Int() int {
	switch s {
	case SampleRate44100:
		return 44100
	case SampleRate48000:
		return 48000
	}
	return 0 // Added for sake of correctness; this should never happen.
}

// Int2SampleRate converts an integer to a SampleRate.
func Int2SampleRate(i int) (SampleRate, error) {
	switch i {
	case 44100:
		return SampleRate44100, nil
	case 48000:
		return SampleRate48000, nil
	}
	return "", fmt.Errorf("invalid sample rate: %d", i)
}
