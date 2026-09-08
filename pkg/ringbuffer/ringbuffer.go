// Package ringbuffer exposes the application's generic ring-buffer API.
package ringbuffer

import argcv "github.com/argcv/ringbuffer"

// RingBuffer wraps argcv's thread-safe generic ring implementation.
type RingBuffer[T any] struct {
	// Ring is the underlying thread-safe circular buffer.
	*argcv.Ring[T]
}

// New creates a generic, thread-safe ring buffer with the given capacity.
func New[T any](capacity int) *RingBuffer[T] {
	return &RingBuffer[T]{Ring: argcv.NewRing[T](capacity)}
}

// SetOverwrite configures whether writes discard the oldest item when full.
func (rb *RingBuffer[T]) SetOverwrite(overwrite bool) *RingBuffer[T] {
	rb.Ring.SetOverwrite(overwrite)
	return rb
}
