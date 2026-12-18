// Package ctxlock provides cancellable admission to existing synchronous gates.
package ctxlock

import (
	"context"
	"sync"
	"time"
)

// Lock acquires mu unless ctx is cancelled. On success the caller owns the lock
// and must unlock it. No background waiter can acquire the gate after return.
func Lock(ctx context.Context, mu *sync.Mutex) error {
	return acquire(ctx, mu.TryLock, mu.Unlock)
}

// RLock is the cancellable read side of an RWMutex.
func RLock(ctx context.Context, mu *sync.RWMutex) error {
	return acquire(ctx, mu.TryRLock, mu.RUnlock)
}

func acquire(ctx context.Context, try func() bool, unlock func()) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if try() {
			if err := ctx.Err(); err != nil {
				unlock()
				return err
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}
