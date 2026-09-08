package stream_test

import (
	"context"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/stream"
)

// TestQueueIsBoundedAndFIFO checks that a capacity-2 queue rejects a third
// push and returns items in insertion order.
func TestQueueIsBoundedAndFIFO(t *testing.T) {
	q := stream.NewQueue[int](2, stream.Callbacks[int]{})

	if !q.Push(1) || !q.Push(2) {
		t.Fatal("expected first two pushes to succeed")
	}
	// Capacity is 2; a third item must be rejected rather than overwriting.
	if q.Push(3) {
		t.Fatal("expected push to fail when queue is full")
	}

	first, ok := q.Receive(context.Background())
	if !ok || first != 1 {
		t.Fatalf("received %d, %t; want 1, true", first, ok)
	}
	second, ok := q.Receive(context.Background())
	if !ok || second != 2 {
		t.Fatalf("received %d, %t; want 2, true", second, ok)
	}
}

// TestQueueCloseWakesReceiver checks that Close unblocks a waiting Receive.
func TestQueueCloseWakesReceiver(t *testing.T) {
	q := stream.NewQueue[int](1, stream.Callbacks[int]{})
	received := make(chan bool, 1)

	go func() {
		_, ok := q.Receive(context.Background())
		received <- ok
	}()

	// Close must wake the blocked receive instead of leaving it waiting.
	q.Close()

	select {
	case ok := <-received:
		if ok {
			t.Fatal("expected receive to fail after close")
		}
	case <-time.After(time.Second):
		t.Fatal("receiver was not woken by close")
	}
}

// TestQueueCloseDrainsQueuedItems checks that Close still delivers items
// already queued, then fails subsequent receives.
func TestQueueCloseDrainsQueuedItems(t *testing.T) {
	q := stream.NewQueue[int](2, stream.Callbacks[int]{})
	if !q.Push(7) {
		t.Fatal("expected push to succeed")
	}
	q.Close()

	// Close must still deliver items that were queued before it ran.
	item, ok := q.Receive(context.Background())
	if !ok || item != 7 {
		t.Fatalf("received %d, %t; want queued item after close", item, ok)
	}
	if _, ok := q.Receive(context.Background()); ok {
		t.Fatal("expected receive to fail after drain")
	}
}

// TestQueueCallbacks checks that OnEnqueue can rewrite an item and OnDequeue
// observes the rewritten value.
func TestQueueCallbacks(t *testing.T) {
	var enqueued, dequeued int
	q := stream.NewQueue[int](1, stream.Callbacks[int]{
		OnEnqueue: func(item int) int {
			enqueued++
			return item + 1
		},
		OnDequeue: func(item int) {
			dequeued = item
		},
	})

	if !q.Push(1) {
		t.Fatal("expected push to succeed")
	}
	item, ok := q.Receive(context.Background())
	if !ok || item != 2 || enqueued != 1 || dequeued != 2 {
		t.Fatalf("got item=%d ok=%t enqueued=%d dequeued=%d", item, ok, enqueued, dequeued)
	}
}
