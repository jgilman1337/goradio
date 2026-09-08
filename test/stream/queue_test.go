package stream_test

import (
	"context"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/stream"
)

func TestQueueIsBoundedAndFIFO(t *testing.T) {
	q := stream.NewQueue[int](2, stream.Callbacks[int]{})

	if !q.Push(1) || !q.Push(2) {
		t.Fatal("expected first two pushes to succeed")
	}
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

func TestQueueCloseWakesReceiver(t *testing.T) {
	q := stream.NewQueue[int](1, stream.Callbacks[int]{})
	received := make(chan bool, 1)

	go func() {
		_, ok := q.Receive(context.Background())
		received <- ok
	}()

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

func TestQueueCloseDrainsQueuedItems(t *testing.T) {
	q := stream.NewQueue[int](2, stream.Callbacks[int]{})
	if !q.Push(7) {
		t.Fatal("expected push to succeed")
	}
	q.Close()

	item, ok := q.Receive(context.Background())
	if !ok || item != 7 {
		t.Fatalf("received %d, %t; want queued item after close", item, ok)
	}
	if _, ok := q.Receive(context.Background()); ok {
		t.Fatal("expected receive to fail after drain")
	}
}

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
