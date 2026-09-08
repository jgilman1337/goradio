package station

import (
	"io"
	"os"
	"time"
)

const streamPollInterval = 100 * time.Millisecond

func (s *Station) runStreamWorker() {
	defer s.wg.Done()

	buffer := make([]byte, s.Stream.ChunkSize())
	chunkDuration := time.Second

	var file *os.File
	var currentPath string

	defer func() {
		if file != nil {
			file.Close()
		}
	}()

	for {
		select {
		case <-s.stop:
			return
		default:
		}

		if !s.Playhead.Playing() {
			time.Sleep(streamPollInterval)
			continue
		}

		path := s.Queue.CurrentSongPath()
		if path == "" {
			time.Sleep(streamPollInterval)
			continue
		}

		if path != currentPath {
			if file != nil {
				file.Close()
				file = nil
			}

			f, err := os.Open(path)
			if err != nil {
				s.Logger.Error("failed to open song", "path", path, "error", err)
				time.Sleep(time.Second)
				continue
			}

			file = f
			currentPath = path
		}

		n, err := file.Read(buffer)
		if err == io.EOF {
			time.Sleep(streamPollInterval)
			continue
		}
		if err != nil {
			s.Logger.Error("failed to read song", "path", currentPath, "error", err)
			time.Sleep(time.Second)
			continue
		}

		s.Stream.Publish(buffer[:n])
		time.Sleep(chunkDuration)
	}
}
