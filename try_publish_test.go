package pubsub

import (
	"context"
	"sync"
	"testing"
	"time"
)

func checkDelivery[T any](t *testing.T, topic *Topic[T], value T, wantDelivered, wantDropped int) {
	t.Helper()

	delivered, dropped := topic.TryPublish(value)

	if delivered != wantDelivered || dropped != wantDropped {
		t.Fatalf("delivery = (%d, %d), want (%d, %d)", delivered, dropped, wantDelivered, wantDropped)
	}
}

func TestTryPublish(t *testing.T) {
	topic := New[int]()
	checkDelivery(t, topic, 1, 0, 0)

	slow := topic.Subscribe(t.Context(), WithBuffer(1))
	fast := topic.Subscribe(t.Context(), WithBuffer(2))

	checkDelivery(t, topic, 1, 2, 0)
	checkDelivery(t, topic, 2, 1, 1)

	if <-slow != 1 || <-fast != 1 || <-fast != 2 {
		t.Fatal("unexpected values")
	}

	checkDelivery(t, topic, 3, 2, 0)
}

func TestTryPublishFiltered(t *testing.T) {
	topic := New[any]()

	ints := topic.SubscribeAs[int](t.Context(), WithBuffer(1))
	topic.SubscribeAs[string](t.Context(), WithDisconnectOnOverflow())

	checkDelivery(t, topic, 1, 1, 0)
	checkDelivery(t, topic, 2, 0, 1)

	if <-ints != 1 || topic.SubscriberCount() != 2 {
		t.Fatal("unexpected subscription state")
	}
}

func TestTryPublishDisconnect(t *testing.T) {
	topic := New[int]()

	ch := topic.Subscribe(t.Context(), WithBuffer(1), WithDisconnectOnOverflow())

	checkDelivery(t, topic, 1, 1, 0)
	checkDelivery(t, topic, 2, 0, 1)
	checkDelivery(t, topic, 3, 0, 0)

	select {
	case v, ok := <-ch:
		if !ok || v != 1 {
			t.Fatal("buffered value lost")
		}

	case <-time.After(time.Second):
		t.Fatal("missing buffered value")
	}

	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("unexpected value")
		}

	case <-time.After(time.Second):
		t.Fatal("subscription not closed")
	}

	if topic.SubscriberCount() != 0 {
		t.Fatal("subscription not removed")
	}
}

func TestTryPublishContendedSubscription(t *testing.T) {
	for _, disconnect := range []bool{false, true} {
		topic := New[int]()

		ctx, cancel := context.WithCancel(t.Context())
		ch := topic.Subscribe(ctx, WithBuffer(1), func(c *subscriptionConfig) { c.disconnectOnOverflow = disconnect })

		sub := topic.snapshot()[0].(*subscription[int, int])
		sub.mu.Lock()

		done := make(chan [2]int, 1)

		go func() {
			d, x := topic.TryPublish(1)
			done <- [2]int{d, x}
		}()

		select {
		case result := <-done:
			sub.mu.Unlock()
			if result != [2]int{0, 1} {
				cancel()
				t.Fatalf("unexpected result %v", result)
			}

		case <-time.After(time.Second):
			sub.mu.Unlock()
			cancel()
			t.Fatal("TryPublish blocked")
		}

		if !disconnect {
			checkDelivery(t, topic, 2, 1, 0)
			if <-ch != 2 {
				t.Fatal("unexpected value")
			}
		}

		cancel()

		select {
		case _, ok := <-ch:
			if ok {
				t.Fatal("unexpected value")
			}

		case <-time.After(time.Second):
			t.Fatal("subscription not closed")
		}
	}
}

func TestTryPublishConcurrentCancellation(t *testing.T) {
	topic := New[int]()
	var wg sync.WaitGroup

	for range 20 {
		ctx, cancel := context.WithCancel(t.Context())
		ch := topic.Subscribe(ctx, WithBuffer(2), WithDisconnectOnOverflow())

		wg.Add(3)

		go func() {
			defer wg.Done()
			for range 20 {
				topic.TryPublish(1)
			}
		}()

		go func() {
			defer wg.Done()
			defer cancel()
			for range 20 {
				if err := topic.Publish(ctx, 2); err != nil {
					return
				}
			}
		}()

		go func() {
			defer wg.Done()
			cancel()
			for range ch {
			}
		}()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent operations did not finish")
	}
}
