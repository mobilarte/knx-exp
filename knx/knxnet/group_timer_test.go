// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"testing"
)

// The time of the group is 100000 at the moment 5000. The latency is 1000, which makes 100 normal.
func testGroupTimer(keeper bool, update *notifyOrigin, highest bool) *groupTimer {
	return &groupTimer{
		latency: 1000, syncLatency: 100, offset: 95000, lastSent: -1,
		keeper: keeper, update: update, deadline: 7777,
		random: func(low, high int64) int64 {
			if highest {
				return high
			}

			return low
		},
	}
}

// 03_08_09 KNX IP Secure v01.01.02 AS.pdf
// 2.2.2.3.2.7 Transition Table
func TestGroupTimer_Transitions(t *testing.T) {
	const now = 5000

	earlier := &notifyOrigin{[6]byte{1}, 1}
	origin := notifyOrigin{[6]byte{2}, 2}

	// Limits for the deadline
	type limits struct{ low, high int64 }

	var (
		unchanged        = limits{7777, 7777}
		keeperPeriodic   = limits{now + 10000, now + 10300}
		followerPeriodic = limits{now + 10400, now + 11400}
		keeperUpdate     = limits{now + 100, now + 200}
		followerUpdate   = limits{now + 300, now + 1300}
	)

	type result struct {
		deadline limits
		value    int64
		keeper   bool
		update   *notifyOrigin
		accepted bool
	}

	for name, test := range map[string]struct {
		wrapper  bool
		received int64
		keeper   bool
		update   *notifyOrigin
		want     result
	}{
		"E01 follower":      {false, 100001, false, nil, result{followerPeriodic, 100001, false, nil, false}},
		"E01 keeper":        {false, 150000, true, nil, result{followerPeriodic, 150000, false, nil, false}},
		"E01 update":        {false, 100001, true, earlier, result{followerPeriodic, 100001, false, nil, false}},
		"E02 highest":       {false, 100000, true, nil, result{followerPeriodic, 100000, false, nil, false}},
		"E02 lowest":        {false, 99901, true, nil, result{followerPeriodic, 100000, false, nil, false}},
		"E02 update":        {false, 99901, false, earlier, result{followerPeriodic, 100000, false, nil, false}},
		"E03 highest":       {false, 99900, true, nil, result{unchanged, 100000, true, nil, false}},
		"E03 lowest":        {false, 99001, false, nil, result{unchanged, 100000, false, nil, false}},
		"E03 update":        {false, 99900, true, earlier, result{unchanged, 100000, true, earlier, false}},
		"E04 follower":      {false, 99000, false, nil, result{followerUpdate, 100000, false, &origin, false}},
		"E04 keeper":        {false, 0, true, nil, result{keeperUpdate, 100000, true, &origin, false}},
		"E04 update":        {false, 99000, true, earlier, result{unchanged, 100000, true, earlier, false}},
		"E05 follower":      {true, 100001, false, nil, result{followerPeriodic, 100001, false, nil, true}},
		"E05 stays keeper":  {true, 150000, true, nil, result{keeperPeriodic, 150000, true, nil, true}},
		"E05 update":        {true, 150000, true, earlier, result{unchanged, 150000, true, earlier, true}},
		"E06 stays keeper":  {true, 99901, true, nil, result{keeperPeriodic, 100000, true, nil, true}},
		"E06 update":        {true, 99901, false, earlier, result{unchanged, 100000, false, earlier, true}},
		"E07 highest":       {true, 99900, false, nil, result{unchanged, 100000, false, nil, true}},
		"E07 lowest":        {true, 99001, true, nil, result{unchanged, 100000, true, nil, true}},
		"E07 update":        {true, 99001, true, earlier, result{unchanged, 100000, true, earlier, true}},
		"E08 follower":      {true, 99000, false, nil, result{followerUpdate, 100000, false, &origin, false}},
		"E08 keeper":        {true, 0, true, nil, result{keeperUpdate, 100000, true, &origin, false}},
		"E08 update":        {true, 99000, true, earlier, result{unchanged, 100000, true, earlier, false}},
		"E08 a day too old": {true, 100000 - 86400000, false, nil, result{followerUpdate, 100000, false, &origin, false}},
	} {
		for _, highest := range []bool{false, true} {
			timer := testGroupTimer(test.keeper, test.update, highest)
			accepted := false

			if test.wrapper {
				accepted = timer.received(now, test.received, origin)
			} else {
				timer.notified(now, test.received, origin)
			}

			deadline := test.want.deadline.low
			if highest {
				deadline = test.want.deadline.high
			}

			if timer.deadline != deadline || timer.value(now) != test.want.value || timer.keeper != test.want.keeper ||
				accepted != test.want.accepted {
				t.Errorf("%s: got %+v, accepted %v", name, timer, accepted)
			}

			if (timer.update == nil) != (test.want.update == nil) ||
				timer.update != nil && *timer.update != *test.want.update {
				t.Errorf("%s: got update %v, want %v", name, timer.update, test.want.update)
			}
		}
	}
}

// E09
func TestGroupTimer_Send(t *testing.T) {
	timer := testGroupTimer(true, nil, false)

	// Packets within the same millisecond need different times.
	for i := range int64(3) {
		if value := timer.send(5000); value != 100000+i {
			t.Errorf("packet %d: got time %d", i, value)
		}
	}

	if value := timer.send(5001); value != 100003 {
		t.Errorf("one millisecond later: got time %d", value)
	}

	if value := timer.send(6000); value != 101002 || timer.deadline != 16000 || !timer.keeper {
		t.Errorf("one second later: got time %d, %+v", value, timer)
	}

	update := &notifyOrigin{}
	timer = testGroupTimer(true, update, false)
	timer.send(5000)

	if timer.deadline != 7777 || timer.update != update {
		t.Errorf("update has been canceled: %+v", timer)
	}
}

// E10
func TestGroupTimer_Expired(t *testing.T) {
	for _, update := range []*notifyOrigin{nil, {[6]byte{1}, 1}} {
		timer := testGroupTimer(false, update, false)

		if got := timer.expired(5000); got != update {
			t.Errorf("got origin %v, want %v", got, update)
		}

		if !timer.keeper || timer.update != nil || timer.deadline != 15000 {
			t.Errorf("got %+v", timer)
		}
	}
}
