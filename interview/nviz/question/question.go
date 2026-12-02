// Write Do: call fn, and retry it when it fails.
//
//   - at most attempts tries in total
//   - wait longer after each failure, with jitter, starting around base
//   - give up at once if the context is cancelled, and say so
//   - never sleep past the context's deadline
//   - return the last error if every attempt failed, and say how many there were
//
// Decide which errors are worth retrying and be ready to defend it.
//
// Run it when you want to. There is no hidden test suite.

package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is permanent: retrying it is pointless.
var ErrNotFound = errors.New("not found")

// Do is yours to write.
func Do(ctx context.Context, attempts int, base time.Duration, fn func(ctx context.Context) error) error {
	//TODO:
	return errors.New("not implemented")
}

func main() {
	// Succeeds on the third try.
	tries := 0
	flaky := func(ctx context.Context) error {
		tries++
		if tries < 3 {
			return errors.New("connection reset")
		}
		return nil
	}

	start := time.Now()
	err := Do(context.Background(), 5, 20*time.Millisecond, flaky)
	fmt.Printf("flaky: err=%v after %d tries in %v\n",
		err, tries, time.Since(start).Round(10*time.Millisecond))

	// Permanent: should stop after one.
	tries = 0
	permanent := func(ctx context.Context) error {
		tries++
		return ErrNotFound
	}
	err = Do(context.Background(), 5, 20*time.Millisecond, permanent)
	fmt.Printf("permanent: err=%v after %d tries\n", err, tries)

	// Cancelled while waiting to retry.
	tries = 0
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start = time.Now()
	err = Do(ctx, 10, 50*time.Millisecond, func(ctx context.Context) error {
		tries++
		return errors.New("timeout")
	})
	fmt.Printf("cancelled: err=%v after %d tries in %v\n",
		err, tries, time.Since(start).Round(10*time.Millisecond))
}
