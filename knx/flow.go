// Licensed under the MIT license which can be found in the LICENSE file.

// Described in 03_08_05 Routing v01.05.01 AS.pdf, 2.3.5 Flow control handling.

package knx

import (
	"sync"
	"time"
)

const (
	// A device must not request a longer wait time. Longer ones are limited, so that a faulty device
	// cannot block sending for up to a minute.
	maxBusyWaitTime = 100 * time.Millisecond

	// Busy frames within this time are caused by the same overload and counted once.
	busyCountInterval = 10 * time.Millisecond

	// Upper limit of the random additional wait time per counted busy frame.
	busyRandomTime = 50 * time.Millisecond

	// Time per counted busy frame before the counter starts to decrease.
	busySlowDuration = 100 * time.Millisecond

	// Interval in which the counter decreases.
	busyDecreaseInterval = 5 * time.Millisecond
)

// flowControl determines how long sending is inhibited by RoutingBusy frames.
type flowControl struct {
	mu sync.Mutex

	// End of the longest requested wait time.
	waitUntil time.Time

	// End of the wait time, including the random additional time.
	blockedUntil time.Time

	// Number of recent busy frames, and when the last one has been counted.
	count       int
	lastCounted time.Time

	// Time from which on the counter decreases.
	slowUntil time.Time
}

// busy handles a RoutingBusy frame. The parameter random has to be in the range [0, 1].
func (fc *flowControl) busy(now time.Time, waitTime time.Duration, random float64) {
	fc.mu.Lock()
	defer fc.mu.Unlock()

	if elapsed := now.Sub(fc.slowUntil); fc.count > 0 && elapsed > 0 {
		steps := elapsed / busyDecreaseInterval
		fc.count = max(0, fc.count-int(steps))
	}

	if fc.count == 0 || now.Sub(fc.lastCounted) >= busyCountInterval {
		fc.count++
		fc.lastCounted = now
	}

	// The longer of the remaining and the new wait time counts.
	if until := now.Add(min(waitTime, maxBusyWaitTime)); until.After(fc.waitUntil) {
		fc.waitUntil = until
	}

	count := time.Duration(fc.count)
	fc.blockedUntil = fc.waitUntil.Add(time.Duration(random * float64(count*busyRandomTime)))
	fc.slowUntil = fc.blockedUntil.Add(count * busySlowDuration)
}

// remaining returns how long sending is still inhibited. It is zero or negative if sending is
// allowed.
func (fc *flowControl) remaining(now time.Time) time.Duration {
	fc.mu.Lock()
	defer fc.mu.Unlock()

	return fc.blockedUntil.Sub(now)
}

// wait blocks until sending is allowed. It returns false if done has been closed before.
func (fc *flowControl) wait(done <-chan struct{}) bool {
	for {
		// Further busy frames may have arrived in the meantime, so check again after waiting.
		remaining := fc.remaining(time.Now())
		if remaining <= 0 {
			return true
		}

		select {
		case <-done:
			return false
		case <-time.After(remaining):
		}
	}
}
