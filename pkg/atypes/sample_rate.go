package atypes

import "fmt"

// DefaultSampleRate is the station Hz when the manifest omits
// audio_stream.sample_rate. The full default stream is MP3 at 192 kbps / 44100 Hz.
const DefaultSampleRate = SampleRate44100

//go:generate go tool go-enum --marshal --forceupper --mustparse --values --names --no-iota

// SampleRate is a station output sample rate in hertz.
// ENUM(44100, 48000)
type SampleRate string

// SampleRate2Int converts a SampleRate to an integer.
func (s SampleRate) SampleRate2Int() int {
	switch s {
	case SampleRate44100:
		return 44100
	case SampleRate48000:
		return 48000
	}
	return 0
}

// Int2SampleRate converts an integer to a SampleRate.
func Int2SampleRate(i int) (SampleRate, error) {
	switch i {
	case 44100:
		return SampleRate44100, nil
	case 48000:
		return SampleRate48000, nil
	}
	return "", fmt.Errorf("atypes: invalid sample rate: %d", i)
}
