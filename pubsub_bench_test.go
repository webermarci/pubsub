package pubsub_test

import (
	"context"
	"testing"
	"time"

	"github.com/webermarci/pubsub"
)

func BenchmarkPublish(b *testing.B) {
	topic := pubsub.New[int]()
	ctx, cancel := context.WithCancel(b.Context())
	defer cancel()

	subscription := topic.Subscribe(ctx)
	go func() {
		for range subscription {
		}
	}()

	b.ResetTimer()
	for b.Loop() {
		if err := topic.Publish(ctx, 1); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPublish_Contention(b *testing.B) {
	topic := pubsub.New[int]()
	ctx, cancel := context.WithCancel(b.Context())
	defer cancel()

	for range 10 {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}

				subscriptionCtx, subscriptionCancel := context.WithCancel(ctx)
				subscription := topic.Subscribe(subscriptionCtx)
				go func() {
					for range subscription {
					}
				}()
				time.Sleep(10 * time.Microsecond)
				subscriptionCancel()
			}
		}()
	}

	b.ResetTimer()
	for b.Loop() {
		if err := topic.Publish(ctx, 1); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPublish_FanOut100(b *testing.B) {
	topic := pubsub.New[int]()
	ctx, cancel := context.WithCancel(b.Context())
	defer cancel()

	for range 100 {
		subscription := topic.Subscribe(ctx)
		go func() {
			for range subscription {
			}
		}()
	}

	b.ResetTimer()
	for b.Loop() {
		if err := topic.Publish(ctx, 1); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPublish_SubscribeAsConcrete(b *testing.B) {
	topic := pubsub.New[any]()
	ctx, cancel := context.WithCancel(b.Context())
	defer cancel()

	subscription := topic.SubscribeAs[int](ctx)
	go func() {
		for range subscription {
		}
	}()

	b.ResetTimer()
	for b.Loop() {
		if err := topic.Publish(ctx, 1); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPublish_SubscribeAsMixed(b *testing.B) {
	topic := pubsub.New[any]()
	ctx, cancel := context.WithCancel(b.Context())
	defer cancel()

	for range 10 {
		matching := topic.SubscribeAs[int](ctx)
		go func() {
			for range matching {
			}
		}()
		topic.SubscribeAs[string](ctx)
	}

	b.ResetTimer()
	for b.Loop() {
		if err := topic.Publish(ctx, 1); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPublish_SubscribeAsFanOut100(b *testing.B) {
	topic := pubsub.New[any]()
	ctx, cancel := context.WithCancel(b.Context())
	defer cancel()

	for range 100 {
		subscription := topic.SubscribeAs[int](ctx)
		go func() {
			for range subscription {
			}
		}()
	}

	b.ResetTimer()
	for b.Loop() {
		if err := topic.Publish(ctx, 1); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTryPublish(b *testing.B) {
	for _, tc := range []struct {
		name  string
		count int
		drain bool
	}{{"Empty", 0, false}, {"Delivered", 1, true}, {"Dropped", 1, false}, {"FanOut100", 100, true}} {
		b.Run(tc.name, func(b *testing.B) {
			topic := pubsub.New[int]()
			channels := make([]<-chan int, 0, tc.count)
			for range tc.count {
				channels = append(channels, topic.Subscribe(b.Context(), pubsub.WithBuffer(1)))
			}
			if !tc.drain {
				topic.TryPublish(0)
			}
			b.ReportAllocs()
			for b.Loop() {
				delivered, dropped := topic.TryPublish(1)
				if tc.drain {
					if delivered != tc.count || dropped != 0 {
						b.Fatal("unexpected delivery")
					}
					for _, ch := range channels {
						<-ch
					}
				} else if delivered != 0 || dropped != tc.count {
					b.Fatal("unexpected drop count")
				}
			}
		})
	}
}
