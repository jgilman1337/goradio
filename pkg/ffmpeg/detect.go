package ffmpeg

import (
	"fmt"
	"os/exec"

	ffprobe "gopkg.in/vansante/go-ffprobe.v2"
)

// ffmpegPath and ffprobePath contain the binaries resolved from PATH when the
// package is initialized. They are shared by all operations that use the
// default Options values.
var (
	ffmpegPath  string
	ffprobePath string
)

// init resolves the FFmpeg executables once when the package is imported.
func init() {
	ffmpegPath = initFFmpeg()
	ffprobePath = initFFprobe()
	ffprobe.SetFFProbeBinPath(ffprobePath)
}

// initFFmpeg resolves the ffmpeg executable from PATH.
func initFFmpeg() string {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		panic(fmt.Sprintf("ffmpeg: ffmpeg not found on PATH: %v", err))
	}

	return path
}

// initFFprobe resolves the ffprobe executable from PATH.
func initFFprobe() string {
	path, err := exec.LookPath("ffprobe")
	if err != nil {
		panic(fmt.Sprintf("ffmpeg: ffprobe not found on PATH: %v", err))
	}

	return path
}
