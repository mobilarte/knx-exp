// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

// Fixed delays for notifications in milliseconds.
// 03_08_09 KNX IP Secure v01.01.02 AS.pdf
// 2.2.2.3.2.2 Parameters
const (
	minKeeperPeriodicNotify = 10000
	minKeeperUpdateNotify   = 100

	// Fraction of the latency tolerance that is normal in the network.
	syncLatencyFraction = 10
)

// notifyOrigin identifies the packet that a notification answers.
type notifyOrigin struct {
	serialNumber [6]byte
	tag          uint16
}

// groupTimer is the time that all devices of a multicast group share, and the rules for keeping it
// synchronized. All values are in milliseconds. It does not read a clock itself: now is the time since any
// fixed moment, and must never decrease.
// 2.2.2.3.2 Timer sync state machine
type groupTimer struct {
	latency, syncLatency int64

	// Returns a random number between the limits.
	random func(low, high int64) int64

	// Difference between the time of the group and now.
	offset int64

	// Last time used for an encrypted packet.
	lastSent int64

	// A time keeper corrects others faster than the time followers do.
	keeper bool

	// Time for sending the next notification, compared with now.
	deadline int64

	// The notification will answer this outdated packet. It is nil for a periodic notification.
	update *notifyOrigin
}

// value returns the time of the group.
func (timer *groupTimer) value(now int64) int64 {
	return now + timer.offset
}

// advance sets the time of the group, but never back.
func (timer *groupTimer) advance(now, received int64) {
	timer.offset = max(timer.offset, received-now)
}

// schedulePeriodic is action A3.
func (timer *groupTimer) schedulePeriodic(now int64) {
	low := int64(minKeeperPeriodicNotify)
	high := low + 3*timer.syncLatency

	if !timer.keeper {
		low = high + timer.syncLatency
		high = low + 10*timer.syncLatency
	}

	timer.update = nil
	timer.deadline = now + timer.random(low, high)
}

// updateDelay returns the limits for answering an outdated packet.
func (timer *groupTimer) updateDelay() (low, high int64) {
	low = minKeeperUpdateNotify
	high = low + timer.syncLatency

	if !timer.keeper {
		low = high + timer.syncLatency
		high = low + 10*timer.syncLatency
	}

	return low, high
}

// scheduleUpdate is action A4, unless another answer is already scheduled.
func (timer *groupTimer) scheduleUpdate(now int64, origin notifyOrigin) {
	if timer.update != nil {
		return
	}

	low, high := timer.updateDelay()
	timer.update = &origin
	timer.deadline = now + timer.random(low, high)
}

// notified handles a received notification, which must have been verified.
func (timer *groupTimer) notified(now, received int64, origin notifyOrigin) {
	switch value := timer.value(now); {
	case received > value-timer.syncLatency: // E01 and E02
		timer.advance(now, received)
		timer.keeper = false
		timer.schedulePeriodic(now)
	case received > value-timer.latency: // E03
	default: // E04
		timer.scheduleUpdate(now, origin)
	}
}

// received handles a received encrypted packet, which must have been verified. It returns false if the
// packet is outdated and must be discarded.
func (timer *groupTimer) received(now, received int64, origin notifyOrigin) bool {
	switch value := timer.value(now); {
	case received > value-timer.syncLatency: // E05 and E06
		timer.advance(now, received)

		if timer.update == nil {
			timer.schedulePeriodic(now)
		}
	case received > value-timer.latency: // E07
	default: // E08
		timer.scheduleUpdate(now, origin)
		return false
	}

	return true
}

// send returns the time for an encrypted packet. This is event E09. Every packet gets a different time, so
// that the encryption is unique.
func (timer *groupTimer) send(now int64) int64 {
	timer.advance(now, timer.lastSent+1)
	timer.lastSent = timer.value(now)

	if timer.update == nil {
		timer.schedulePeriodic(now)
	}

	return timer.lastSent
}

// expired is called when the deadline has been reached. This is event E10. It returns what the notification
// answers, or nil for a periodic one.
func (timer *groupTimer) expired(now int64) *notifyOrigin {
	update := timer.update
	timer.keeper = true
	timer.schedulePeriodic(now)

	return update
}
