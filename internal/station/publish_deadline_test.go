package station

import (
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
)

// TestPublishDeadlineSustainsNominalByteRate simulates twenty paced publishes
// with a fixed FFmpeg read delay and checks the average delivery rate stays
// near one chunk per wall second.
func TestPublishDeadlineSustainsNominalByteRate(t *testing.T) {
	ph := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:      -1,
		TotalLength:     time.Minute,
		InitialPosition: 0,
		PublishDriven:   true,
	})
	ph.AddListener()
	s := &Station{Playhead: ph, stop: make(chan struct{})}
	var clock streamClock

	const (
		chunks         = 20
		chunkSize      = 24000
		readDelay      = 70 * time.Millisecond
		chunkPace      = time.Second
		nominalBytesPS = chunkSize
	)

	start := time.Now()
	bytes := 0
	for i := 0; i < chunks; i++ {
		readStarted := time.Now()
		time.Sleep(readDelay)
		bytes += chunkSize
		s.paceAfterPublish(&clock, chunkPace)
		if i == 0 && readStarted.IsZero() {
			t.Fatal("readStarted must be captured")
		}
	}
	elapsed := time.Since(start)
	rate := float64(bytes) / elapsed.Seconds()
	if rate < float64(nominalBytesPS)*0.97 || rate > float64(nominalBytesPS)*1.03 {
		t.Fatalf("delivery rate=%.0f bytes/s, want about %d over %s", rate, nominalBytesPS, elapsed)
	}
}
