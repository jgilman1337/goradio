package imagemagick

import (
	"crypto/rand"
	"image/color"
	"math"
	"math/big"
)

// RandomVibrantColor returns a saturated, bright opaque color.
// Hue:        0–359°
// Saturation: 70–100%  (avoids grays and washed-out colors)
// Value:      65–95%   (avoids blacks and near-whites)
func RandomVibrantColor() color.RGBA {
	h := float64(randomInt(360))
	s := 0.70 + float64(randomInt(31))/100.0 // 0.70–1.00
	v := 0.65 + float64(randomInt(31))/100.0 // 0.65–0.95

	r, g, b := hsvToRGB(h, s, v)

	return color.RGBA{
		R: uint8(r * 255),
		G: uint8(g * 255),
		B: uint8(b * 255),
		A: 255,
	}
}

// hsvToRGB converts HSV where:
// h is [0, 360), s and v are [0, 1].
func hsvToRGB(h, s, v float64) (r, g, b float64) {
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60.0, 2)-1))
	m := v - c

	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}

	return r + m, g + m, b + m
}

// randomInt returns a cryptographically random integer in [0, max).
func randomInt(max int) int {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		panic(err)
	}
	return int(n.Int64())
}
