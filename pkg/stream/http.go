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
//	source and encoder -> one station format -> HTTPStream -> N client queues
//
// The station should have one encoded output format, such as opus at 128 kbps
// or MP3 at 256 kbps. HTTPStream does not encode or change formats; it
// distributes the already-encoded bytes it receives through Publish.
//
// HTTPStream's queues are transport buffers, not track history. They preserve
// a short sequence of encoded audio for each client independently. When a
// client's queue fills, that client is disconnected instead of having
// arbitrary encoded bytes overwritten. Track metadata and completed-song
// history belong to the station layer and should use their own data model.
package stream

import (
	"crypto/rand"
	"encoding/binary"
	"net/http"
	"sync/atomic"
	"time"

	cmap "github.com/orcaman/concurrent-map/v2"
)

const (
	// These defaults apply only to durations. The audio bitrate is always
	// supplied by the caller because it describes the caller's encoder.
	defaultChunkDuration = time.Second
	defaultQueueDuration = 5 * time.Second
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
	// non-positive value uses a five-second queue.
	QueueDuration time.Duration
	// Headers maps each HTTP header name to the value written in every
	// client's response. For example, "Content-Type": "audio/mpeg" tells
	// the browser how to interpret the stream. The map is copied by
	// NewHTTPStream, so later changes to the caller's map have no effect.
	Headers map[string]string
}

// HTTPStream publishes audio to connected HTTP clients.
//
// It owns the per-client queues and HTTP transport, while callers remain
// responsible for producing encoded audio and calling Publish. Each connected
// client receives the same byte sequence in publication order. A client's
// queue is bounded by QueueDuration; when it fills, that client is removed
// rather than receiving an incomplete or reordered audio stream.
type HTTPStream struct {
	// clients contains one queue for each active HTTP request. The concurrent
	// map permits publishing while clients connect and disconnect.
	clients cmap.ConcurrentMap[uint64, *Queue[[]byte]]
	// headers contains the private copy of HTTPConfig. Headers used for each
	// response. It is not modified after construction, so a concurrent map is
	// not necessary for this field.
	headers map[string]string
	// chunkSize is the recommended encoded byte count for one chunk.
	chunkSize int
	// queueSize is the maximum number of chunks retained by each client.
	queueSize int
	// nextID is only a fallback if secure client ID generation fails.
	nextID atomic.Uint64
}

// NewHTTPStream creates an HTTP audio stream with bounded client queues.
//
// BitrateKbps must be positive. NewHTTPStream panics for an invalid bitrate.
// ChunkDuration and QueueDuration default to one second and five seconds,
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

	// Copy headers so callers can safely reuse or modify their configuration
	// map after this constructor returns.
	headers := make(map[string]string, len(config.Headers))
	for key, value := range config.Headers {
		headers[key] = value
	}

	// The stream is now fully configured: clients will be added by ServeHTTP,
	// and published audio will be copied into each client's bounded queue.
	return &HTTPStream{
		clients:   cmap.NewWithCustomShardingFunction[uint64, *Queue[[]byte]](shardID),
		headers:   headers,
		chunkSize: chunkSize,
		queueSize: queueSize,
	}
}

// ChunkSize returns the recommended number of encoded bytes to read for one
// Publish call. It is calculated from BitrateKbps and ChunkDuration. The
// producer may publish smaller or larger chunks, but using this size keeps
// queue capacity and real-time pacing predictable. The value is based on
// decimal kilobits (1 kbps = 1,000 bits per second).
func (s *HTTPStream) ChunkSize() int {
	return s.chunkSize
}

// Publish adds one encoded audio chunk to every connected client. The audio
// must be in the format described by the response headers, such as MP3 when
// Content-Type is "audio/mpeg"; HTTPStream does not encode or validate it.
//
// Each client receives an independent copy because callers may reuse their
// input buffer. Publish does not block on a client whose queue is full; that
// client is disconnected instead. Publishing when there are no clients is a
// no-op. Audio published before a client connects is not replayed to that
// client.
func (s *HTTPStream) Publish(audio []byte) {
	for item := range s.clients.IterBuffered() {
		if !item.Val.Push(audio) {
			item.Val.Close()
			s.clients.Remove(item.Key)
		}
	}
}

// Close disconnects all currently connected clients.
func (s *HTTPStream) Close() {
	for item := range s.clients.IterBuffered() {
		item.Val.Close()
		s.clients.Remove(item.Key)
	}
}

// ServeHTTP registers the request as a client and streams subsequently
// published audio to it until the request is canceled, the client disconnects,
// or its queue overflows. It writes the configured headers and flushes every
// published chunk. ServeHTTP is intended to be used as an http.Handler.
//
// The request does not receive audio that was published before it connected.
// If the client cannot consume data quickly enough to fill its queue, the
// stream closes that client rather than dropping bytes from the middle of the
// encoded stream.
func (s *HTTPStream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Each HTTP request gets a unique queue. This prevents one slow browser
	// from delaying or consuming audio intended for another browser.
	clientID := s.newClientID()
	client := NewQueue[[]byte](s.queueSize, Callbacks[[]byte]{
		// Publish may receive a reusable producer buffer, so make a copy
		// before storing the bytes in this client's queue.
		OnEnqueue: func(audio []byte) []byte {
			return append([]byte(nil), audio...)
		},
	})
	s.clients.Set(clientID, client)
	defer func() {
		// Remove the client and close its queue on every exit path: request
		// cancellation, write failure, queue overflow, or server shutdown.
		s.clients.Remove(clientID)
		client.Close()
	}()

	// Headers such as Content-Type and Icecast metadata are configured by
	// the caller and applied to every connected client.
	for key, value := range s.headers {
		w.Header().Set(key, value)
	}

	// Flush is required for a live stream. Without it, net/http could wait
	// and combine multiple chunks before sending them to the browser.
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is unsupported", http.StatusInternalServerError)
		return
	}

	// The loop continues until the request is canceled, the client disconnects,
	// or its queue overflows.
	for {
		// Receive blocks until Publish supplies the next chunk or the
		// request is canceled. It returns chunks in publication order.
		audio, ok := client.Receive(r.Context())
		if !ok {
			return
		}

		// Write hands the encoded bytes to net/http, which sends them over
		// the response's underlying TCP connection.
		if _, err := w.Write(audio); err != nil {
			return
		}

		// Make this chunk available to the browser immediately instead of
		// waiting for net/http's normal response buffering.
		flusher.Flush()
	}
}

// newClientID returns a random ID for a connected client. The atomic fallback
// preserves uniqueness within this HTTPStream if the system random source is
// unavailable.
func (s *HTTPStream) newClientID() uint64 {
	var id uint64
	if err := binary.Read(rand.Reader, binary.LittleEndian, &id); err == nil {
		return id
	}
	return s.nextID.Add(1)
}

// shardID is a simple hash function that distributes keys evenly across
// a fixed number of shards. The hash function is not cryptographically secure,
// but it is simple and fast, and it is sufficient for this use case.
func shardID(key uint64) uint32 {
	return uint32(key ^ (key >> 32))
}
