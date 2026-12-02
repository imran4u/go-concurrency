package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

// ErrNotFound is permanent: retrying it is pointless.
var ErrNotFound = errors.New("not found")

// Do executes fn up to `attempts` times with exponential backoff, jitter,
// permanent-error short-circuiting, and strict context cancellation/deadline respect.
func Do(ctx context.Context, attempts int, base time.Duration, fn func(ctx context.Context) error) error {
	// Step 1: Validate input parameters.
	// If attempts <= 0, no execution should happen. Return an informative error immediately.
	if attempts <= 0 {
		return errors.New("attempts must be greater than 0")
	}

	var lastErr error

	// Step 2: Loop up to `attempts` times (0-indexed: 0, 1, ..., attempts-1).
	// Note: Unlike the original draft that waited *before* the first attempt using a ticker,
	// the first attempt (attempt == 0) should execute immediately without sleeping.
	for attempt := 0; attempt < attempts; attempt++ {

		// Step 3: Check context before every attempt.
		// If the context was cancelled or expired right before starting an attempt,
		// give up immediately and wrap ctx.Err() so the caller knows why it stopped.
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("retry aborted due to context cancellation: %w", err)
		}

		// Step 4: Execute the target function.
		err := fn(ctx)
		if err == nil {
			// Success! Return nil immediately.
			return nil
		}
		lastErr = err

		// Step 5: Decide which errors are worth retrying (Permanent vs. Transient).
		// Rationale to defend in an interview:
		// - `ErrNotFound`: Resource doesn't exist; retrying without state mutation won't fix it.
		// - `context.Canceled` / `context.DeadlineExceeded`: If fn itself returned a context
		//   error (either from our ctx or an inner timeout), or if our parent ctx is now done,
		//   retrying violates caller intent or wastes remaining budget.
		// - Everything else (e.g., "connection reset", "timeout", 503s) is treated as transient
		//   and safe to retry. (In production, you might also define an `interface{ Temporary() bool }`
		//   or `IsRetryable(error) bool` predicate).
		if errors.Is(err, ErrNotFound) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("non-retryable error after %d attempt(s): %w", attempt+1, err)
		}

		// Step 6: Do not sleep after the final failed attempt.
		// If this was the last allowed try (attempt == attempts - 1), break out of the loop
		// immediately instead of sleeping unnecessarily.
		if attempt == attempts-1 {
			break
		}

		// Step 7: Calculate exponential backoff with "Full Jitter".
		// Exponential growth: base * 2^attempt (e.g., 20ms, 40ms, 80ms, 160ms...).
		// Full Jitter picks a random duration in [0, backoff] (or [backoff/2, backoff] if you want
		// delays strictly "around base"). Here we use Full Jitter: rand(0, backoff) + base/2
		// so the first wait centers closely around `base` while preventing thundering herds.
		backoff := base * (1 << attempt) // base * 2^attempt
		// Guard against integer overflow if `attempts` is very large.
		if backoff <= 0 {
			backoff = base
		}
		// Add jitter: pick a value between [backoff/2, backoff + backoff/2] so it averages `backoff`
		// and starts right around `base`.
		half := backoff / 2
		sleepDuration := half + rand.N(backoff+1)

		// Step 8: Never sleep past the context's deadline.
		// Check if ctx has a deadline. If the remaining time until the deadline is shorter than
		// our planned `sleepDuration`, there is no point sleeping until timeout—or if we cap it,
		// we won't oversleep. Even better: if remaining <= 0, abort right away; otherwise cap
		// sleepDuration so the timer wakes up right at the deadline (or before).
		if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				return fmt.Errorf("retry aborted: context deadline exceeded after %d attempt(s): %w", attempt+1, ctx.Err())
			}
			if sleepDuration > remaining {
				sleepDuration = remaining
			}
		}

		// Step 9: Wait using `time.NewTimer` (not `time.NewTicker` or `time.After`).
		// Why NewTimer + defer/Stop?
		// - `time.NewTicker` fires repeatedly and leaks if not stopped.
		// - `time.After` inside a loop leaks memory until the timer fires if ctx cancels early.
		// - `time.NewTimer` with `timer.Stop()` cleans up resources immediately upon cancellation.
		timer := time.NewTimer(sleepDuration)
		select {
		case <-ctx.Done():
			timer.Stop() // Prevent timer leak when context cancels early.
			return fmt.Errorf("retry cancelled while waiting after %d attempt(s): %w", attempt+1, ctx.Err())
		case <-timer.C:
			// Backoff elapsed cleanly; proceed to the next iteration.
		}
	}

	// Step 10: Every attempt failed.
	// Return the last error wrapped with the total number of attempts made.
	return fmt.Errorf("all %d attempts failed; last error: %w", attempts, lastErr)
}

func main() {
	// Test 1: Succeeds on the third try.
	// Expected: 3 tries total, 2 backoff sleeps (~20ms + ~40ms = ~60ms), err == nil.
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

	// Test 2: Permanent error should stop immediately after 1 try without sleeping.
	tries = 0
	permanent := func(ctx context.Context) error {
		tries++
		return ErrNotFound
	}
	err = Do(context.Background(), 5, 20*time.Millisecond, permanent)
	fmt.Printf("permanent: err=%v after %d tries\n", err, tries)

	// Test 3: Context cancelled/timed out while waiting to retry.
	// Expected: 1 try, then sleeps ~50ms, capped/interrupted at 30ms by ctx timeout.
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
