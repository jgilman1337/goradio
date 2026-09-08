package ffmpeg

import (
	"log/slog"
	"strings"

	ffmpeggo "github.com/warmans/ffmpeg-go/v2"
)

func init() {
	ffmpeggo.LogCompiledCommand = false
}

func runStream(stream *ffmpeggo.Stream) error {
	cmd := stream.Compile()
	logCompiledStream(cmd.Path, stream.GetArgs())
	return cmd.Run()
}

func logCompiledStream(ffmpegPath string, args []string) {
	slog.Default().With("logger", "ffmpeg").Debug(
		"compiled command",
		"command",
		formatCompiledCommand(ffmpegPath, args),
	)
}

func formatCompiledCommand(ffmpegPath string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, ffmpegPath)
	for _, arg := range args {
		parts = append(parts, redactFFmpegArg(arg))
	}
	return strings.Join(parts, " ")
}

func redactFFmpegArg(arg string) string {
	const prefix = "METADATA_BLOCK_PICTURE="
	if i := strings.Index(arg, prefix); i >= 0 {
		return arg[:i+len(prefix)] + "<omitted>"
	}
	return arg
}
