package station

import (
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// mount is one encoded listener output on a station. Each mount has its own
// FFmpeg worker and HTTP fan-out. All mounts share the station playhead.
type mount struct {
	// name is the YAML audio_streams map key and the ?stream= selector.
	name string
	// config is the codec, bitrate, sample rate, and clock rate for this mount.
	config *AudioStream
	// stream fans encoded bytes to HTTP listeners on this mount.
	stream *stream.HTTPStream
}

// HTTPStream returns the named mount, or the default mount when name is empty.
func (s *Station) HTTPStream(name string) (*stream.HTTPStream, bool) {
	if s == nil {
		return nil, false
	}
	if name == "" {
		if s.Stream != nil {
			return s.Stream, true
		}
		return nil, false
	}
	for _, m := range s.mounts {
		if m != nil && m.name == name && m.stream != nil {
			return m.stream, true
		}
	}
	return nil, false
}

// ListenerCount is the number of open /listen bodies across every mount.
func (s *Station) ListenerCount() int {
	if s == nil {
		return 0
	}
	if len(s.mounts) > 0 {
		total := 0
		for _, m := range s.mounts {
			if m != nil && m.stream != nil {
				total += m.stream.ClientCount()
			}
		}
		return total
	}
	if s.Stream != nil {
		return s.Stream.ClientCount()
	}
	return 0
}

// PeakListenerCount is the high-water mark of concurrent listeners across
// every mount at the same instant.
func (s *Station) PeakListenerCount() int {
	if s == nil {
		return 0
	}
	if peak := int(s.peakListeners.Load()); peak > 0 {
		return peak
	}
	if s.Stream != nil {
		return s.Stream.PeakClientCount()
	}
	return 0
}

// StreamListenerCounts returns the current /listen count per mount name.
func (s *Station) StreamListenerCounts() map[string]int {
	if s == nil || len(s.mounts) == 0 {
		return nil
	}
	counts := make(map[string]int, len(s.mounts))
	for _, m := range s.mounts {
		if m == nil || m.stream == nil {
			continue
		}
		counts[m.name] = m.stream.ClientCount()
	}
	return counts
}

// noteListenerTotal records the station-wide peak after a mount count change.
func (s *Station) noteListenerTotal() {
	if s == nil {
		return
	}
	total := int64(s.ListenerCount())
	for {
		prev := s.peakListeners.Load()
		if total <= prev {
			return
		}
		if s.peakListeners.CompareAndSwap(prev, total) {
			return
		}
	}
}

// clockDriverName is the mount that advances the shared playhead. The default
// mount wins when it has listeners; otherwise the first mount with clients.
func (s *Station) clockDriverName() string {
	if s == nil {
		return ""
	}
	if name := s.liveClockDriverName(); name != "" {
		s.lastClockDriver.Store(name)
		return name
	}
	if name, ok := s.lastClockDriver.Load().(string); ok {
		return name
	}
	return ""
}

// liveClockDriverName is the mount that currently has HTTP listeners.
func (s *Station) liveClockDriverName() string {
	if s == nil {
		return ""
	}
	if s.Stream != nil && s.Stream.ClientCount() > 0 {
		if s.Manifest != nil && s.Manifest.AudioStream != nil && s.Manifest.AudioStream.Name != "" {
			return s.Manifest.AudioStream.Name
		}
		if len(s.mounts) > 0 && s.mounts[0] != nil {
			return s.mounts[0].name
		}
		return legacyAudioStreamName
	}
	for _, m := range s.mounts {
		if m != nil && m.stream != nil && m.stream.ClientCount() > 0 {
			return m.name
		}
	}
	return ""
}

// drivesPlayhead reports whether m currently owns playhead and queue advance.
func (s *Station) drivesPlayhead(m *mount) bool {
	if s == nil || m == nil {
		return false
	}
	return s.clockDriverName() == m.name
}

// playheadClockRate is this mount's publish pacing scale relative to realtime.
func (m *mount) playheadClockRate() float64 {
	if m == nil || m.config == nil || m.config.PlayheadClockRate <= 0 {
		return defaultPlayheadClockRate
	}
	return m.config.PlayheadClockRate
}

// transcodeOptions is the FFmpeg encode settings for this mount.
func (m *mount) transcodeOptions() ffmpeg.TranscodeOptions {
	if m == nil || m.config == nil {
		return ffmpeg.TranscodeOptions{}
	}
	return ffmpeg.TranscodeOptions{
		Format:     m.config.Format,
		Bitrate:    m.config.Bitrate,
		SampleRate: m.config.SampleRate,
	}
}
