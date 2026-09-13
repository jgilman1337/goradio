// Package stream provides bounded producer-consumer queues for stream data.
package stream

import (
	"context"
	"sync"
)

// Queue is a bounded FIFO queue safe for one or more producers and consumers.
//
// Push never blocks. It returns false when the queue is full or closed.
// Receive blocks until an item is available, the queue is closed, or ctx is
// canceled.
type Queue[T any] struct {
	// items is the bounded FIFO storage. A channel provides synchronization
	// for concurrent producers and consumers.
	items chan T
	// done is closed by Close to reject future pushes and wake receivers.
	done chan struct{}
	// once makes Close safe to call from multiple goroutines.
	once sync.Once
	// hooks are invoked around successful queue operations.
	hooks Callbacks[T]
}

// Callbacks customize the work performed when an item enters or leaves a
// queue. Callbacks run in the goroutine calling Push or Receive and should
// therefore be quick and safe for the concurrency pattern used by the caller.
type Callbacks[T any] struct {
	// OnEnqueue transforms an item before it is stored. It is useful for
	// copying reference-backed values such as byte slices.
	OnEnqueue func(T) T
	// OnDequeue runs after an item has been removed successfully.
	OnDequeue func(T)
}

// NewQueue creates a queue with the provided maximum number of items and
// optional enqueue/dequeue callbacks. Capacity is a count of items, not a
// count of bytes or a duration.
func NewQueue[T any](capacity int, hooks Callbacks[T]) *Queue[T] {
	if capacity <= 0 {
		panic("stream: queue capacity must be positive")
	}

	return &Queue[T]{
		items: make(chan T, capacity),
		done:  make(chan struct{}),
		hooks: hooks,
	}
}

// Close prevents future pushes and wakes any waiting receivers. It is safe to
// call Close more than once and does not close the underlying item channel,
// allowing concurrent Push calls to exit without a send-on-closed-channel
// panic.
func (q *Queue[T]) Close() {
	q.once.Do(func() {
		close(q.done)
	})
}

// Push adds item unless the queue is full or closed. It never waits for a
// consumer. If OnEnqueue is configured, it runs before the capacity check and
// before the item is stored.
func (q *Queue[T]) Push(item T) bool {
	if q.hooks.OnEnqueue != nil {
		item = q.hooks.OnEnqueue(item)
	}

	// Reject immediately if Close already ran, so a full queue is not
	// confused with a shutdown queue.
	select {
	case <-q.done:
		return false
	default:
		// Still open; try the bounded send next.
	}

	select {
	case q.items <- item:
		return true
	case <-q.done:
		// Closed while waiting for buffer space.
		return false
	default:
		// Buffer is full; the producer must drop this client.
		return false
	}
}

// DropPending removes queued items that have not been received yet. Close
// does not run and the queue remains usable for future Push calls.
func (q *Queue[T]) DropPending() int {
	dropped := 0
	for {
		select {
		case <-q.done:
			return dropped
		case <-q.items:
			dropped++
		default:
			return dropped
		}
	}
}

// Receive waits for and returns the oldest queued item. After Close it still
// returns items that were already queued, then ok=false. ctx must not be nil.
func (q *Queue[T]) Receive(ctx context.Context) (item T, ok bool) {
	for {
		select {
		case item = <-q.items:
			if q.hooks.OnDequeue != nil {
				q.hooks.OnDequeue(item)
			}
			return item, true
		case <-ctx.Done():
			// Listener canceled; leave remaining items for Close/drain.
			return item, false
		case <-q.done:
			// Drain remaining items after Close so a client still
			// receives audio that was queued before disconnect.
			select {
			case item = <-q.items:
				if q.hooks.OnDequeue != nil {
					q.hooks.OnDequeue(item)
				}
				return item, true
			default:
				// Queue is empty and closed.
				return item, false
			}
		}
	}
}
