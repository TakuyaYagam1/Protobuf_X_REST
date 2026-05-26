package cache

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wahrwelt-kit/go-logkit"
)

type Invalidator interface {
	Enqueue(key string)
}

const (
	queueSize      = 100
	maxAttempts    = 3
	defaultWorkers = 3
	baseDelay      = 100 * time.Millisecond
	drainTimeout   = 5 * time.Second
)

type retryInvalidator struct {
	cache       Cache
	logger      logkit.Logger
	queue       chan string
	workers     int
	maxAttempts int
	stopped     atomic.Bool
	baseDelay   time.Duration
}

func NewRetryInvalidator(cache Cache, logger logkit.Logger) *retryInvalidator {
	return &retryInvalidator{
		cache:       cache,
		logger:      logger,
		queue:       make(chan string, queueSize),
		workers:     defaultWorkers,
		maxAttempts: maxAttempts,
		baseDelay:   baseDelay,
	}
}

func (i *retryInvalidator) retryDelete(ctx context.Context, key string) error {
	var lastErr error

	for attempt := 1; attempt <= i.maxAttempts; attempt++ {
		err := i.cache.Del(ctx, key)
		if err == nil {
			return nil
		}
		lastErr = err

		if attempt == i.maxAttempts {
			break
		}

		delay := i.baseDelay * time.Duration(attempt)

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}

	return fmt.Errorf("retry invalidator - retry delete - max attempts reached: %w", lastErr)
}

func (i *retryInvalidator) drainQueue(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			i.logger.Info("retry invalidator - drain timeout", nil)
			return

		case key, ok := <-i.queue:
			if !ok {
				return
			}
			if err := i.retryDelete(ctx, key); err != nil {
				i.logger.Error("retry invalidator - drain - retry delete", logkit.Fields{
					"error": err,
					"key":   key,
				})
			}

		default:
			return
		}
	}
}

func (i *retryInvalidator) Enqueue(key string) {
	if key == "" {
		return
	}
	if i.stopped.Load() {
		return
	}
	select {
	case i.queue <- key:
	default:
		i.logger.Error("retry invalidator - enqueue - queue is full", logkit.Fields{
			"key": key,
		})
	}
}

func (i *retryInvalidator) runWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case key, ok := <-i.queue:
			if !ok {
				return
			}
			err := i.retryDelete(ctx, key)
			if err != nil {
				i.logger.Error("retry invalidator - run - retry delete", logkit.Fields{
					"error": err,
					"key":   key,
				})
			}
		}
	}
}

func (i *retryInvalidator) Run(ctx context.Context) error {
	var wg sync.WaitGroup

	for w := 1; w <= i.workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			i.runWorker(ctx)
		}()
	}

	<-ctx.Done()
	i.stopped.Store(true)
	wg.Wait()

	drainCtx, cancel := context.WithTimeout(context.Background(), drainTimeout)
	defer cancel()

	i.drainQueue(drainCtx)

	return nil
}
