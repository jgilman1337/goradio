// Package stream provides bounded audio streams with HTTP delivery.
//
// An HTTPStream is a fan-out publisher: the caller produces encoded audio and
// publishes each chunk, and the stream delivers that chunk independently to
// every currently connected HTTP client. Each client has a private bounded
// queue, so a slow client cannot block other clients or consume unlimited
// memory.
//
// The intended audio pipeline is:
//
//	source and encoder -> one HTTPStream per station mount -> N client queues
//
// A station may have several mounts (Icecast-style audio_streams). Each
// HTTPStream is one mount: it does not encode or change formats; it
// distributes the already-encoded bytes it receives through Publish.
//
// HTTPStream's queues are transport buffers, not track history. They preserve
// a short sequence of encoded audio for each client independently. When a
// client's queue fills, unplayed catch-up is dropped so the HTTP body stays
// open at the live edge. Track metadata and completed-song
// history belong to the station layer and should use their own data model.
//
// Late joiners are handled the way Icecast does, because FFmpeg only writes
// one sequential encode to a pipe. SetPreamble stores codec headers (Ogg
// OpusHead/OpusTags or an ID3v2 tag for MP3) and sends them to each new
// client before live audio. Song boundaries do not emit an Ogg EOS page or
// close the HTTP body: EOS means the entire media stream ended, not that one
// track ended. MP3 listeners receive a new ID3v2 tag and the next frames
// without EOF. AAC listeners receive ADTS frames directly because browsers
// require an ADTS sync word at the start of the stream.
//
// MP3 and AAC do not need stored headers. FFmpeg emits MPEG frames and ADTS,
// each with its own sync word, so a new client receives the most recent
// encoded chunk and the decoder resyncs on its own.
//
// # Client-side buffer (progressive HTTP limitation)
//
// HTTPStream caps each listener's server-side queue (default about two
// seconds of audio). That cap applies only while bytes are still inside
// goradio waiting to be written to the HTTP response body. It does not
// bound what a browser retains after decoding.
//
// Progressive HTTP delivery (one long-lived GET, Icecast-style) decouples
// download from playback in the client. Browsers decode into an HTML audio
// element (or MediaSource) and keep a decoded backlog measured as
// buffered.end minus currentTime: audio the server already sent but the
// listener has not yet heard. The station paces Publish at the configured
// nominal byte rate (X kbps is about X/8 kilobytes per wall second). Connect
// bursts, song-boundary tails, and player rebuffer policy can still leave a
// large decoded backlog, but steady buffer growth during normal playback
// means the server is over-sending relative to that rate. goradio cannot
// trim or discard decoded audio inside the browser.
//
// Listeners who must stay near the live edge need a different delivery
// contract (for example HLS/DASH with a short sliding window, periodic
// reconnect, or an explicit client seek-to-live policy). UI that must match
// what the listener hears on progressive HTTP should follow in-band timing
// (for goradio, ICY metadata at playback) rather than the station playhead
// alone. See demo/now_playing/README.md for a full listener-facing write-up.
package stream

import (
	"crypto/rand"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	cmap "github.com/orcaman/concurrent-map/v2"

	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

const (
	// defaultChunkDuration is the Publish window when HTTPConfig leaves
	// ChunkDuration unset. It is a pacing hint, not an encoder setting.
	defaultChunkDuration = time.Second
	// defaultQueueDuration is how much audio a slow client may buffer
	// before it is disconnected rather than blocking the publisher.
	defaultQueueDuration = 2 * time.Second
	// opusBurstChunks is how many recent Opus audio publishes a late joiner
	// gets after codec headers. One paced chunk is enough to prime decoders
	// without dumping several seconds of backlog on connect.
	opusBurstChunks = 1
)

// HTTPConfig configures an HTTP audio stream.
//
// BitrateKbps is the encoded audio bitrate in decimal kilobits per second.
// It is required and must be positive. ChunkDuration controls the amount of
// audio the producer should provide in each Publish call. QueueDuration is
// the maximum amount of audio retained for a client that is temporarily
// slower than the producer. Non-positive durations use the package defaults.
// Headers are copied when the stream is created and written to every
// response.
type HTTPConfig struct {
	// BitrateKbps is the encoded audio bitrate, in decimal kilobits per
	// second. It is required and must be positive.
	BitrateKbps int
	// ChunkDuration is the amount of audio represented by one Publish call.
	// A non-positive value uses a one-second chunk.
	ChunkDuration time.Duration
	// QueueDuration is the maximum amount of audio retained for each client
	// while that client is temporarily slower than the publisher. A
	// non-positive value uses a two-second queue. This cap applies only to
	// bytes still inside goradio before they are written to the HTTP body;
	// it does not bound decoded audio the browser keeps after playback
	// starts (see "Client-side buffer" in the package doc).
	QueueDuration time.Duration
	// Headers maps each HTTP header name to the value written in every
	// client's response. For example, "Content-Type": "audio/mpeg" tells
	// the browser how to interpret the stream. The map is copied by
	// NewHTTPStream, so later changes to the caller's map have no effect.
	Headers map[string]string
	// Format is the station output format. It selects late-join behavior:
	// Opus prepends Ogg codec headers, while MP3 and AAC burst the latest
	// encoded chunk. FFmpeg already frames those bitstreams.
	Format atypes.Format
	// IcyMetaInt is the ICY metadata interval in audio bytes. Clients that
	// send Icy-MetaData: 1 receive Icy-Metaint and in-band StreamTitle
	// blocks so IcecastMetadataPlayer's icy mode can demux. A non-positive
	// value uses DefaultIcyMetaInt (16000). Ogg-only clients do not send
	// that header and receive an unframed bitstream.
	IcyMetaInt int
	// OnClientCountChange is called after an HTTP listener is added or
	// removed, with the previous and new number of open listener bodies.
	OnClientCountChange func(previous, current int)
}

// HTTPStream publishes audio to connected HTTP clients.
//
// It owns the per-client queues and HTTP transport, while callers remain
// responsible for producing encoded audio and calling Publish. Each connected
// client receives the same byte sequence in publication order. A client's
// queue is bounded by QueueDuration; when it fills, that client is removed
// rather than receiving an incomplete or reordered audio stream.
//
// QueueDuration does not limit how much decoded audio a browser may retain on
// a long-lived progressive HTTP connection; see "Client-side buffer
// (progressive HTTP limitation)" in the package doc.
type HTTPStream struct {
	// clients contains one queue for each active HTTP request. The concurrent
	// map permits publishing while clients connect and disconnect.
	clients cmap.ConcurrentMap[string, *Queue[[]byte]]
	// headers contains the private copy of HTTPConfig.Headers used for each
	// response. It is not modified after construction, so a concurrent map is
	// not necessary for this field.
	headers map[string]string
	// format selects preamble versus encoded-chunk burst for late joiners.
	format atypes.Format
	// mu protects preamble, burst, and coordinating a new client with Publish.
	mu sync.Mutex
	// preamble is the codec header blob sent to each new listener, such as
	// Ogg Opus identification and comment pages.
	preamble []byte
	// burst is the most recent Publish payload, used so an MP3 or AAC client
	// can start immediately. Those formats are already framed by FFmpeg.
	burst []byte
	// recent is the last Opus audio publishes, replayed after preamble so a
	// late joiner has decodeable pages instead of waiting on the next chunk.
	recent [][]byte
	// chunkSize is the recommended encoded byte count for one chunk.
	chunkSize int
	// queueSize is the maximum number of chunks retained by each client.
	queueSize int
	// icyMetaInt is the ICY metadata interval for clients that request it.
	icyMetaInt int
	// icyPayload is the current Icecast in-band metadata payload.
	icyPayload string
	// icyGeneration bumps on each track or ICY payload change so in-band
	// metadata is sent immediately instead of waiting for the next interval.
	icyGeneration atomic.Uint64
	// listenSong is the current track, used to stamp POSITION on MP3
	// ID3 for a late joiner without pushing a new tag at live listeners.
	listenSong *ffmpeg.Metadata
	// id3Pending is an incomplete FFmpeg ID3v2 tag split across Publish
	// calls. Live MP3 must not send those bytes; browsers treat a tag-only
	// body as a finished file.
	id3Pending []byte
	// encoding is true while FFmpeg is producing chunks. Late-join replay
	// is suppressed when false so a leftover MP3/AAC/Opus fragment cannot
	// look like a finished file.
	encoding bool
	// playheadMS is the station encoder clock, updated as audio is published.
	playheadMS atomic.Int64
	// peakClients is the high-water mark of simultaneous /listen bodies.
	peakClients atomic.Int64
	// onClientCountChange receives listener lifecycle notifications.
	onClientCountChange func(previous, current int)
}

// NewHTTPStream creates an HTTP audio stream with bounded client queues.
//
// BitrateKbps must be positive. NewHTTPStream panics for an invalid bitrate.
// ChunkDuration and QueueDuration default to one second and two seconds,
// respectively, when they are non-positive. Queue capacity is rounded up to
// contain at least one complete chunk.
//
// The returned stream is ready to use as an http.Handler:
//
//	http.Handle("/stream", httpStream)
//
// Call ChunkSize to determine the recommended read size for the producer,
// then pass each filled read buffer to Publish.
func NewHTTPStream(config HTTPConfig) *HTTPStream {
	// The stream cannot calculate a useful chunk size without knowing the
	// encoder's bitrate. Unlike the duration settings, bitrate has no safe
	// package default because it must match the actual audio being produced.
	if config.BitrateKbps <= 0 {
		panic("stream: bitrate must be positive")
	}

	// Durations are convenience settings. The caller may leave them unset,
	// while the bitrate above remains explicitly required.
	if config.ChunkDuration <= 0 {
		config.ChunkDuration = defaultChunkDuration
	}
	if config.QueueDuration <= 0 {
		config.QueueDuration = defaultQueueDuration
	}

	// Convert the encoded bitrate from kilobits per second to bytes per
	// second, then calculate how many bytes represent one chunk duration.
	bytesPerSecond := int64(config.BitrateKbps) * 1000 / 8
	chunkSize := int(bytesPerSecond * int64(config.ChunkDuration) / int64(time.Second))
	if chunkSize < 1 {
		chunkSize = 1
	}

	// Queues store whole chunks, so round up when QueueDuration is not an
	// exact multiple of ChunkDuration. Always retain room for one chunk.
	queueSize := int((config.QueueDuration + config.ChunkDuration - 1) / config.ChunkDuration)
	if queueSize < 1 {
		queueSize = 1
	}
	icyMetaInt := config.IcyMetaInt
	if icyMetaInt <= 0 {
		icyMetaInt = DefaultIcyMetaInt
	}

	// Copy headers so callers can safely reuse or modify their configuration
	// map after this constructor returns.
	headers := make(map[string]string, len(config.Headers))
	for key, value := range config.Headers {
		headers[key] = value
	}

	// The stream is now fully configured: clients will be added by ServeHTTP,
	// and published audio will be copied into each client's bounded queue.
	return &HTTPStream{
		clients:             cmap.NewWithCustomShardingFunction[string, *Queue[[]byte]](shardID),
		headers:             headers,
		format:              config.Format,
		chunkSize:           chunkSize,
		queueSize:           queueSize,
		icyMetaInt:          icyMetaInt,
		onClientCountChange: config.OnClientCountChange,
	}
}

// ClientCount is the number of open HTTP /listen bodies. It does not
// reflect whether a client has paused its speakers.
func (s *HTTPStream) ClientCount() int {
	if s == nil {
		return 0
	}
	return s.clients.Count()
}

// PeakClientCount is the highest simultaneous /listen count since the
// stream started.
func (s *HTTPStream) PeakClientCount() int {
	if s == nil {
		return 0
	}
	return int(s.peakClients.Load())
}

// ChunkSize returns the recommended number of encoded bytes to read for one
// Publish call. It is calculated from BitrateKbps and ChunkDuration. The
// producer may publish smaller or larger chunks, but using this size keeps
// queue capacity and real-time pacing predictable. The value is based on
// decimal kilobits (1 kbps = 1,000 bits per second).
func (s *HTTPStream) ChunkSize() int {
	return s.chunkSize
}

// SetICY stores the Icecast in-band metadata payload inserted for clients
// that requested Icy-MetaData. Pass FormatICYStreamTitle output.
func (s *HTTPStream) SetICY(payload string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.icyPayload = payload
	s.mu.Unlock()
	s.icyGeneration.Add(1)
}

// SetListenSong stores the current track so a late joiner can receive ID3
// with POSITION. It is not pushed to listeners who are already connected.
func (s *HTTPStream) SetListenSong(song *ffmpeg.Metadata) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.listenSong = song
	s.mu.Unlock()
	s.icyGeneration.Add(1)
}

// SetPlayheadMS records the station encoder clock for the next /listen intro.
func (s *HTTPStream) SetPlayheadMS(positionMS int64) {
	if s == nil {
		return
	}
	if positionMS < 0 {
		positionMS = 0
	}
	s.playheadMS.Store(positionMS)
}

// Publish adds one encoded audio chunk to every connected client. The audio
// must be in the format described by the response headers, such as MP3 when
// Content-Type is "audio/mpeg"; HTTPStream does not encode or validate it.
//
// Each client receives an independent copy because callers may reuse their
// input buffer. Publish does not block on a client whose queue is full; that
// client is jumped to the live edge by dropping unplayed catch-up instead of
// closing the HTTP body. Publishing when there are no clients is a
// no-op. Codec headers from SetPreamble and, for MP3 and AAC, the latest
// encoded chunk are replayed to a client that connects later.
func (s *HTTPStream) Publish(audio []byte) {
	if len(audio) == 0 {
		return
	}

	s.mu.Lock()
	if s.format == atypes.FormatMP3 {
		// FFmpeg writes ID3 before MPEG frames. Publishing that tag as the
		// first body makes HTML5 end the Icecast request at TLEN.
		combined := make([]byte, 0, len(s.id3Pending)+len(audio))
		combined = append(combined, s.id3Pending...)
		combined = append(combined, audio...)
		audio, s.id3Pending = stripLeadingID3(combined)
		if len(audio) == 0 {
			s.mu.Unlock()
			return
		}
	}
	chunk := append([]byte(nil), audio...)
	s.rememberBurstLocked(chunk)
	s.encoding = true

	previous := s.clients.Count()
	for item := range s.clients.IterBuffered() {
		if item.Val.Push(chunk) {
			continue
		}
		// A full queue used to Close the HTTP body, which HTML5 treats as
		// ended. Drop unplayed catch-up instead so the listener stays on
		// the live edge (MP3, AAC, and Opus).
		item.Val.DropPending()
		if !item.Val.Push(chunk) {
			item.Val.Close()
			s.clients.Remove(item.Key)
		}
	}
	count := s.clients.Count()
	s.mu.Unlock()
	if count != previous {
		s.notifyClientCount(previous, count)
	}
}

// SetPreamble stores codec headers that a late joiner needs before live
// audio, such as Ogg Opus identification and comment pages. The bytes are
// copied for future /listen intros only; already-connected clients keep
// receiving live audio without an extra header burst that would increase
// listener lag. An empty preamble clears the stored headers.
func (s *HTTPStream) SetPreamble(p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(p) == 0 {
		s.preamble = nil
		s.burst = nil
		s.recent = nil
		s.id3Pending = nil
		s.encoding = false
		return
	}

	s.preamble = append([]byte(nil), p...)
	s.burst = nil
	s.recent = nil
	s.id3Pending = nil
	s.encoding = false
}

// ClearBurst drops late-join replay without touching connected clients.
// The stream worker calls this when FFmpeg stops after PauseAfter so the
// next /listen cannot send a leftover chunk (plus a cover-art ID3 tag)
// that HTML5 treats as a finished file.
func (s *HTTPStream) ClearBurst() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.burst = nil
	s.recent = nil
	s.id3Pending = nil
	s.encoding = false
}

// FlushClientQueues drops pending audio from every connected listener so a
// song boundary can move clients closer to the live edge. Chunks already
// written to the HTTP response body are not recalled.
func (s *HTTPStream) FlushClientQueues() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for item := range s.clients.IterBuffered() {
		item.Val.DropPending()
	}
}

// DisconnectListeners closes every current HTTP body. Close uses this when
// the station stops. Song boundaries stay on the same HTTP body: next-song
// headers are pushed with SetPreamble without emitting an EOS marker.
// FlushClientQueues drops pending listener audio at song boundaries.
func (s *HTTPStream) DisconnectListeners() {
	s.mu.Lock()
	previous := s.clients.Count()
	for item := range s.clients.IterBuffered() {
		item.Val.Close()
		s.clients.Remove(item.Key)
	}
	count := s.clients.Count()
	s.mu.Unlock()
	if count != previous {
		s.notifyClientCount(previous, count)
	}
}

// Close disconnects all currently connected clients.
func (s *HTTPStream) Close() {
	s.DisconnectListeners()
}

// ServeHTTP registers the request as a client and streams subsequently
// published audio to it until the request is canceled, the client disconnects,
// or its queue overflows. It writes the configured headers and flushes every
// published chunk. ServeHTTP is intended to be used as an http.Handler.
//
// Status 200 is flushed before the first audio byte so SSH port-forwards
// and browsers do not abort a silent TCP connection while FFmpeg starts.
// A new client first receives the current preamble (Opus codec headers) or,
// for MP3 and AAC, the latest encoded chunk FFmpeg already framed. Live audio
// follows. If the client cannot consume data quickly enough to fill its queue,
// the stream closes that client rather than dropping bytes from the middle of
// the encoded stream.
func (s *HTTPStream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Each HTTP request gets a unique queue. This prevents one slow browser
	// from delaying or consuming audio intended for another browser.
	clientID := clientSocketID(r)
	client := NewQueue(s.queueSize, Callbacks[[]byte]{
		// Publish may receive a reusable producer buffer, so make a copy
		// before storing the bytes in this client's queue.
		OnEnqueue: func(audio []byte) []byte {
			return append([]byte(nil), audio...)
		},
	})
	defer func() {
		// Remove the client and close its queue on every exit path: request
		// cancellation, write failure, queue overflow, or server shutdown.
		s.mu.Lock()
		current, present := s.clients.Get(clientID)
		previous := s.clients.Count()
		if present && current == client {
			s.clients.Remove(clientID)
		}
		count := s.clients.Count()
		s.mu.Unlock()
		client.Close()
		if count != previous {
			s.notifyClientCount(previous, count)
		}
	}()

	// Headers such as Content-Type and Icecast metadata are configured by
	// the caller and applied to every connected client.
	for key, value := range s.headers {
		w.Header().Set(key, value)
	}

	var out io.Writer = w
	// In-band ICY is only inserted when the client sends Icy-MetaData: 1.
	// HTML5 audio elements open a separate /listen connection without that
	// header, so Opus bodies stay valid Ogg while IcecastMetadataPlayer reads
	// metadata from its own ICY-aware fetch.
	if wantsICY(r) {
		w.Header().Set("Icy-Metaint", strconv.Itoa(s.icyMetaInt))
		var metadataSong *ffmpeg.Metadata
		var metadataPayload string
		var metadataGeneration uint64
		out = newICYWriter(w, s.icyMetaInt, func() string {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.listenSong != nil {
				gen := s.icyGeneration.Load()
				if metadataSong != s.listenSong || gen != metadataGeneration {
					metadataSong = s.listenSong
					metadataGeneration = gen
					metadataPayload = FormatICYMetadata(
						s.listenSong,
						s.playheadMS.Load(),
						true,
					)
				}
				return metadataPayload
			}
			return s.icyPayload
		}, func() uint64 { return s.icyGeneration.Load() })
	}

	// Flush is required for a live stream. Without it, net/http could wait
	// and combine multiple chunks before sending them to the browser.
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is unsupported", http.StatusInternalServerError)
		return
	}

	s.mu.Lock()
	intro, pending, alignOgg := s.snapshotIntroLocked()
	previous := s.clients.Count()
	if existing, ok := s.clients.Get(clientID); ok {
		// One socket identity represents one listener. This can occur when a
		// browser retries before its previous request has fully unwound.
		existing.Close()
	}
	s.clients.Set(clientID, client)
	s.noteClientPeak(s.clients.Count())
	count := s.clients.Count()
	s.mu.Unlock()
	s.notifyClientCount(previous, count)

	// Flush 200 before FFmpeg publishes. Holding headers until the first
	// chunk leaves the TCP connection silent; SSH forwards and browsers
	// abort that as NS_BINDING_ABORTED (chi then logs status 0, bytes 0).
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	// Headers-only or leftover intros look like a finished file for MP3,
	// AAC, and Opus. Wait for Publish before writing the HTTP body.
	if len(intro) == 0 {
		audio, received := client.Receive(r.Context())
		if !received {
			return
		}
		s.mu.Lock()
		intro, pending, alignOgg = s.snapshotIntroLocked()
		s.mu.Unlock()
		if len(intro) == 0 {
			intro = append([]byte(nil), audio...)
		}
	}

	// One clock per /listen body so a late joiner's Ogg timestamps start at 0.
	var joinClock opusJoinClock
	writeAudio := func(audio []byte) error {
		// Opus late joiners must not see the encoder's absolute granule clock.
		if s.format == atypes.FormatOPUS {
			audio = rebaseOpusGranules(audio, &joinClock)
		}
		// Rebase can drop a headers-only slice; skip the TCP write.
		if len(audio) == 0 {
			return nil
		}
		// The TCP write failed; stop rather than blocking Publish.
		if _, err := out.Write(audio); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}

	if len(intro) > 0 {
		if err := writeAudio(intro); err != nil {
			return
		}
	}

	// snapshotIntroLocked may already hold a complete Ogg page in pending.
	// Flush it before Receive; a late joiner will not see another Publish.
	if alignOgg && len(pending) > 0 {
		joined, done := alignOpusJoin(pending)
		if done {
			alignOgg = false
			pending = nil
			if len(joined) > 0 {
				if err := writeAudio(joined); err != nil {
					return
				}
			}
		}
	}

	// The loop continues until the request is canceled, the client disconnects,
	// or its queue overflows.
	for {
		// Receive blocks until Publish supplies the next chunk or the
		// request is canceled. It returns chunks in publication order.
		audio, ok := client.Receive(r.Context())
		if !ok {
			// Context canceled, client gone, or this queue was closed.
			return
		}
		if alignOgg {
			pending = append(pending, audio...)
			out, done := alignOpusJoin(pending)
			if !done {
				// Still mid-page; wait for the next Publish before writing.
				continue
			}
			alignOgg = false
			pending = nil
			audio = out
			if len(audio) == 0 {
				// Headers-only join; live pages follow on later Receives.
				continue
			}
		}

		// Write hands the encoded bytes to net/http, which sends them over
		// the response's underlying TCP connection.
		if err := writeAudio(audio); err != nil {
			// The TCP write failed; stop rather than blocking Publish.
			return
		}
	}
}

// noteClientPeak records n if it is a new high-water mark of simultaneous
// /listen bodies. CompareAndSwap retries if another client connected first.
func (s *HTTPStream) noteClientPeak(n int) {
	for {
		old := s.peakClients.Load()
		if int64(n) <= old {
			// Another client already recorded an equal or higher peak.
			return
		}
		if s.peakClients.CompareAndSwap(old, int64(n)) {
			return
		}
		// Lost the race; reload and try again.
	}
}

// notifyClientCount reports a changed number of open listener bodies.
func (s *HTTPStream) notifyClientCount(previous, current int) {
	if s.onClientCountChange != nil {
		s.onClientCountChange(previous, current)
	}
}

// burstOnConnectLocked reports whether late joiners should receive the
// latest framed MP3/AAC chunk. The caller must hold mu.
func (s *HTTPStream) burstOnConnectLocked() bool {
	return s.format == atypes.FormatMP3 || s.format == atypes.FormatAAC
}

// rememberBurstLocked stores the latest chunk for late-join replay. Opus
// keeps a short ring of recent pages; MP3/AAC keep only the last frame burst.
func (s *HTTPStream) rememberBurstLocked(chunk []byte) {
	if s.format == atypes.FormatOPUS {
		s.recent = append(s.recent, chunk)
		if len(s.recent) > opusBurstChunks {
			s.recent = append([][]byte(nil), s.recent[len(s.recent)-opusBurstChunks:]...)
		}
		return
	}
	if s.burstOnConnectLocked() {
		if s.format == atypes.FormatAAC {
			chunk = alignAACFrame(chunk)
		}
		if s.format == atypes.FormatMP3 {
			chunk = alignMPEGFrame(chunk)
		}
		s.burst = chunk
	}
}

// alignAACFrame drops leading bytes before the first ADTS sync word. FFmpeg
// reads from a pipe in arbitrary byte chunks, so a late listener's burst may
// otherwise begin in the middle of an AAC frame.
func alignAACFrame(chunk []byte) []byte {
	for i := 0; i+1 < len(chunk); i++ {
		if chunk[i] == 0xff && chunk[i+1]&0xf6 == 0xf0 {
			return chunk[i:]
		}
	}
	return chunk
}

// alignMPEGFrame drops leading bytes before the first MP3 frame sync.
func alignMPEGFrame(chunk []byte) []byte {
	for i := 0; i+1 < len(chunk); i++ {
		if chunk[i] == 0xff && chunk[i+1]&0xe0 == 0xe0 {
			return chunk[i:]
		}
	}
	return chunk
}

// hasFramedAudioLocked reports whether p starts with a decoder-ready frame.
// The caller must hold mu.
func hasFramedAudioLocked(format atypes.Format, p []byte) bool {
	if len(p) < 2 {
		return false
	}
	switch format {
	case atypes.FormatAAC:
		return p[0] == 0xff && p[1]&0xf6 == 0xf0
	case atypes.FormatMP3:
		return p[0] == 0xff && p[1]&0xe0 == 0xe0
	default:
		return len(p) > 0
	}
}

// snapshotIntroLocked returns bytes a new client should hear immediately,
// plus any Opus audio that still needs a fresh-page join. The caller must
// hold mu.
func (s *HTTPStream) snapshotIntroLocked() (intro, pending []byte, alignOgg bool) {
	if !s.encoding {
		// Encoder is stopped or opening. A leftover burst looks finished.
		return nil, nil, false
	}
	positionMS := s.playheadMS.Load()
	if len(s.preamble) > 0 {
		intro = append([]byte(nil), s.preamble...)
		if s.format == atypes.FormatOPUS {
			// Live OpusTags must not carry DURATION; HTML5/ICY players
			// treat it as the length of the whole /listen body.
			intro = StampOpusTags(intro, positionMS, 0)
			var body []byte
			for _, chunk := range s.recent {
				body = append(body, chunk...)
			}
			out, done := alignOpusJoin(body)
			if done && len(out) > 0 {
				// Burst already starts on a fresh page; send it with headers.
				return append(intro, out...), nil, false
			}
			if !done && len(body) > 0 {
				// Hold a truncated page until ServeHTTP sees more audio.
				return intro, body, true
			}
			// Headers without audio look like a finished Ogg file.
			return nil, nil, false
		}
		frames := s.burst
		if s.format == atypes.FormatMP3 {
			frames, _ = stripLeadingID3(frames)
			frames = alignMPEGFrame(frames)
		}
		if s.burstOnConnectLocked() && !hasFramedAudioLocked(s.format, frames) {
			// ID3-only or empty intros look like a finished file.
			return nil, nil, false
		}
		if s.format == atypes.FormatMP3 && s.listenSong != nil {
			if tagged := EncodeID3v2Live(s.listenSong, positionMS); len(tagged) > 0 {
				intro = tagged
			}
		}
		if s.burstOnConnectLocked() && len(frames) > 0 {
			intro = append(intro, frames...)
		}
		return intro, nil, false
	}
	if s.burstOnConnectLocked() && len(s.burst) > 0 {
		frames := s.burst
		if s.format == atypes.FormatMP3 {
			frames, _ = stripLeadingID3(frames)
			frames = alignMPEGFrame(frames)
		}
		if !hasFramedAudioLocked(s.format, frames) {
			return nil, nil, false
		}
		intro = append([]byte(nil), frames...)
		// MP3 late joiners get a restamped ID3 tag. AAC must begin on an
		// ADTS sync word; browsers and IcecastMetadataPlayer reject a
		// leading ID3 tag on audio/aac.
		if s.format == atypes.FormatMP3 && s.listenSong != nil {
			if tagged := EncodeID3v2Live(s.listenSong, positionMS); len(tagged) > 0 {
				return append(tagged, intro...), nil, false
			}
		}
		return intro, nil, false
	}
	return nil, nil, s.format == atypes.FormatOPUS
}

// wantsICY reports whether the client asked for Icecast in-band metadata.
func wantsICY(r *http.Request) bool {
	if r == nil {
		return false
	}
	v := r.Header.Get("Icy-MetaData")
	if v == "" {
		v = r.Header.Get("Icy-Metadata")
	}
	return v == "1"
}

// clientSocketID returns the peer address used as the listener identity.
func clientSocketID(r *http.Request) string {
	rint, _ := rand.Int(rand.Reader, big.NewInt(math.MaxInt64))
	if r != nil && r.RemoteAddr != "" {
		cid := r.RemoteAddr
		if rint != nil {
			cid = fmt.Sprintf("%s+%d", cid, rint.Int64()) // Explicitly add a random number to the end to prevent collisions when multiple listeners connect from the same IP.
		}
		return cid
	}
	return "unknown" // Shouldn't ever be hit.
}

// shardID is a simple hash function that distributes string keys evenly
// across a fixed number of shards.
func shardID(key string) uint32 {
	var hash uint32
	for i := 0; i < len(key); i++ {
		hash = hash*31 + uint32(key[i])
	}
	return hash
}
