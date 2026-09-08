package station

import "fmt"

//go:generate go tool go-enum --marshal --sql --forceupper --mustparse --values --names --no-iota

// ENUM(64, 128, 192, 256, 320)
type Bitrate string

// DefaultBitrate is the default bitrate for a station.
const DefaultBitrate = Bitrate128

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
	return 0 // Added for sake of correctness; this should never happen.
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
	return "", fmt.Errorf("invalid bitrate: %d", i)
}
