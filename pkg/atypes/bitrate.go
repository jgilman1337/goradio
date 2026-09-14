package atypes

import "fmt"

// DefaultBitrate is the station kbps when the manifest omits
// audio_stream.bitrate. The full default stream is MP3 at 192 kbps / 44100 Hz.
const DefaultBitrate = Bitrate192

//go:generate go tool go-enum --marshal --forceupper --mustparse --values --names --no-iota

// Bitrate is a station output bitrate in kilobits per second.
// ENUM(64, 128, 192, 256, 320)
type Bitrate string

// Bitrate2Int converts a Bitrate to an integer.
func (b Bitrate) Bitrate2Int() int {
	switch b {
	case Bitrate64:
		return 64
	case Bitrate128:
		return 128
	case Bitrate192:
		return 192
	case Bitrate256:
		return 256
	case Bitrate320:
		return 320
	}
	return 0
}

// Int2Bitrate converts an integer to a Bitrate.
func Int2Bitrate(i int) (Bitrate, error) {
	switch i {
	case 64:
		return Bitrate64, nil
	case 128:
		return Bitrate128, nil
	case 192:
		return Bitrate192, nil
	case 256:
		return Bitrate256, nil
	case 320:
		return Bitrate320, nil
	}
	return "", fmt.Errorf("atypes: invalid bitrate: %d", i)
}
