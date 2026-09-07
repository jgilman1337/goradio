package imagemagick

import "os/exec"

// magickPath contains the ImageMagick executable resolved from PATH when the
// package is initialized.
var magickPath string

// init resolves the ImageMagick executable once when the package is imported.
func init() {
	magickPath = initMagick()
}

// initMagick resolves the ImageMagick executable from PATH.
func initMagick() string {
	if path, err := exec.LookPath("magick"); err == nil {
		return path
	}

	// ImageMagick 6 installations commonly expose the legacy convert binary.
	if path, err := exec.LookPath("convert"); err == nil {
		return path
	}

	panic("imagemagick: neither magick nor convert was found on PATH")
}
