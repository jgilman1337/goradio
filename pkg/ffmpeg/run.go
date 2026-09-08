package ffmpeg

import (
	"log/slog"
	"strings"

	ffmpeggo "github.com/warmans/ffmpeg-go/v2"
)

// init disables the ffmpeg-go compiled-command printer; logging is handled
// by logCompiledStream so cover-art metadata can be redacted.
func init() {
	ffmpeggo.LogCompiledCommand = false
}

// runStream compiles and runs an ffmpeg-go stream using the package logger.
func runStream(stream *ffmpeggo.Stream) error {
	cmd := stream.Compile()
	logCompiledStream(cmd.Path, stream.GetArgs())
	return cmd.Run()
}

// logCompiledStream writes the compiled FFmpeg command at debug level.
func logCompiledStream(ffmpegPath string, args []string) {
	slog.Default().With("logger", "ffmpeg").Debug(
		"compiled command",
		"command",
		formatCompiledCommand(ffmpegPath, args),
	)
}

// formatCompiledCommand joins the binary and arguments for debug logs.
func formatCompiledCommand(ffmpegPath string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, ffmpegPath)
	for _, arg := range args {
		parts = append(parts, redactFFmpegArg(arg))
	}
	return strings.Join(parts, " ")
}

// redactFFmpegArg hides METADATA_BLOCK_PICTURE payloads so debug logs stay small.
func redactFFmpegArg(arg string) string {
	const prefix = "METADATA_BLOCK_PICTURE="
	if i := strings.Index(arg, prefix); i >= 0 {
		return arg[:i+len(prefix)] + "<omitted>"
	}
	return arg
}
