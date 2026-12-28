// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"testing"
	"time"
)

func TestFlowControl(t *testing.T) {
	type frame struct {
		at, wait time.Duration
		random   float64
	}

	const ms = time.Millisecond

	tests := []struct {
		name   string
		frames []frame
		// Expected end of the wait time.
		want  time.Duration
		count int
	}{
		{"no random time", []frame{{0, 100 * ms, 0}}, 100 * ms, 1},
		{"random time", []frame{{0, 100 * ms, 0.5}}, 125 * ms, 1},
		{"maximum random time", []frame{{0, 20 * ms, 1}}, 70 * ms, 1},
		{"limited wait time", []frame{{0, time.Minute, 0}}, 100 * ms, 1},
		{"simultaneous frames count once", []frame{{0, 50 * ms, 1}, {0, 50 * ms, 1}, {9 * ms, 20 * ms, 1}}, 100 * ms, 1},
		{"remaining time is longer", []frame{{0, 100 * ms, 0}, {20 * ms, 20 * ms, 0}}, 100 * ms, 2},
		{"new time is longer", []frame{{0, 50 * ms, 0}, {20 * ms, 100 * ms, 0}}, 120 * ms, 2},
		{"random time grows", []frame{{0, 100 * ms, 1}, {10 * ms, 100 * ms, 1}, {20 * ms, 100 * ms, 1}}, 270 * ms, 3},
		// Blocked until 40 ms, slow until 240 ms.
		{"counter is kept", []frame{{0, 20 * ms, 0}, {20 * ms, 20 * ms, 0}, {240 * ms, 20 * ms, 0}}, 260 * ms, 3},
		{"counter decreases", []frame{{0, 20 * ms, 0}, {20 * ms, 20 * ms, 0}, {245 * ms, 20 * ms, 0}}, 265 * ms, 2},
		{"counter is reset", []frame{{0, 20 * ms, 0}, {20 * ms, 20 * ms, 0}, {time.Hour, 20 * ms, 0}}, time.Hour + 20*ms, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fc flowControl

			start := time.Now()
			if fc.remaining(start) > 0 {
				t.Error("Blocked without a busy frame")
			}

			for _, f := range tt.frames {
				fc.busy(start.Add(f.at), f.wait, f.random)
			}

			if got := fc.remaining(start); got != tt.want {
				t.Errorf("Blocked for %v, want %v", got, tt.want)
			}

			if fc.count != tt.count {
				t.Errorf("Got count %d, want %d", fc.count, tt.count)
			}
		})
	}
}
