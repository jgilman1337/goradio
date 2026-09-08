package imagemagick_test

import (
	"math/rand"
	"os"
	"os/exec"
	"testing"

	"github.com/jgilman1337/goradio/pkg/imagemagick"
)

// TestGenerateWordmark writes a random letter wordmark and opens it when OPEN_WORDMARK_TEST=1.
// Run via: `OPEN_WORDMARK_TEST=1 go test -count=1 -v ./test/imagemagick -run TestGenerateWordmark`
func TestGenerateWordmark(t *testing.T) {
	if os.Getenv("OPEN_WORDMARK_TEST") != "1" {
		t.Skip("set OPEN_WORDMARK_TEST=1 to open the generated wordmark")
	}

	letters := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	letter := letters[rand.Intn(len(letters))]

	wordmark, err := imagemagick.GenerateWordmark(
		string(letter),
		imagemagick.DefaultGenerateWordmarkOptions(),
	)
	if err != nil {
		t.Fatalf("failed to generate wordmark: %v", err)
	}
	if len(wordmark) == 0 {
		t.Fatal("generated wordmark is empty")
	}

	file, err := os.CreateTemp("", "wordmark-*.jpg")
	if err != nil {
		t.Fatalf("failed to create temporary wordmark: %v", err)
	}
	if _, err := file.Write(wordmark); err != nil {
		file.Close()
		t.Fatalf("failed to write temporary wordmark: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("failed to close temporary wordmark: %v", err)
	}

	t.Logf("opening generated wordmark: %s", file.Name())
	// macOS `open` launches the default viewer for the JPEG.
	if err := exec.Command("open", file.Name()).Start(); err != nil {
		t.Fatalf("failed to open wordmark: %v", err)
	}
}
