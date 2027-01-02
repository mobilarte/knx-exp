// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"errors"
	"fmt"
	"math"
	"testing"
)

// Test DPT 5.xxx (U₈)
func TestDPT_5(t *testing.T) {
	type DPT5 struct {
		Dpv    DatapointValue
		Min    int
		MinStr string
		Max    int
		MaxStr string
	}

	var types_5 = []DPT5{
		{new(DPT_5001), 0, "0.00 %", 100, "100.00 %"},
		{new(DPT_5003), 0, "0°", 360, "360°"},
		{new(DPT_5004), 0, "0 %", 255, "255 %"},
		{new(DPT_5005), 0, "0", 255, "255"},
		{new(DPT_5010), 0, "0 counter pulses", 255, "255 counter pulses"},
		{new(DPT_5100), 0, "0 fan stage", 255, "255 fan stage"},
	}

	for _, e := range types_5 {
		src := e.Dpv
		if fmt.Sprintf("%s", src) != e.MinStr {
			t.Errorf("%#v has wrong min value [%v]. Should be [%s].", e.Dpv, e.Dpv, e.MinStr)
		}

		err := e.Dpv.Unpack(packU8(uint8(255)))
		if err != nil {
			t.Errorf("Error unpacking %v: %s", e, err)
		}

		if fmt.Sprintf("%s", e.Dpv) != e.MaxStr {
			t.Errorf("%#v has wrong max value [%v]. Should be [%s].", e.Dpv, e.Dpv, e.MaxStr)
		}
	}

	// Compute the quantization error we expect, which is half a step. The margin covers float32
	// inaccuracies.
	const Q = float32(360.0/255.0/2 + 0.0001)

	for i := 0; i <= 36000; i++ {
		value := float32(i) / 100
		src := DPT_5003(value)
		buf := src.Pack()

		var dst DPT_5003

		err := dst.Unpack(buf)
		if err != nil {
			t.Errorf("Unpacking error")
		}

		if math.IsNaN(float64(dst)) {
			t.Errorf("Value [%s] is not a valid number. Original value was [%v].", dst, i)
		}

		if abs(float32(dst)-value) >= Q {
			t.Errorf("Value [%s] after pack/unpack above quantization noise! Original value was [%v], noise is [%f].",
				dst, value, Q)
		}
	}

	src := DPT_5003(320)

	var dst DPT_5003

	err := dst.Unpack(src.Pack())
	if err != nil {
		t.Errorf("Unpacking error")
	}

	if dst.String() != "320°" {
		t.Errorf("Unpacked value is [%v]. Should be [320°].", dst)
	}
}

// The value 255 is reserved and must be ignored on reception.
func TestDPT_5006(t *testing.T) {
	dst := DPT_5006(7)

	if err := dst.Unpack([]byte{0, 255}); !errors.Is(err, ErrInvalidData) {
		t.Errorf("Got error %v, want %v", err, ErrInvalidData)
	}

	if dst != 7 {
		t.Errorf("The value has been changed to %v", dst)
	}

	if err := dst.Unpack([]byte{0, 254}); err != nil || dst != 254 {
		t.Errorf("Got %v (error %v), want 254", dst, err)
	}

	if got := DPT_5006(255).String(); got != "Reserved" {
		t.Errorf("Got %q, want \"Reserved\"", got)
	}
}

// Every value that can be received must survive a round trip.
func TestDPT_5_RoundTrip(t *testing.T) {
	for _, dpv := range []DatapointValue{new(DPT_5001), new(DPT_5003)} {
		for raw := range 256 {
			if err := dpv.Unpack([]byte{0, byte(raw)}); err != nil {
				t.Fatalf("%T: %v", dpv, err)
			}

			if got := dpv.Pack()[1]; got != byte(raw) {
				t.Errorf("%T: got %d, want %d", dpv, got, raw)
			}
		}
	}
}

func TestDPT_5_Rounding(t *testing.T) {
	tests := []struct {
		dpv  DatapointValue
		want byte
	}{
		{new(DPT_5001(-1)), 0},
		{new(DPT_5001(0.1)), 0},
		{new(DPT_5001(0.3)), 1},
		{new(DPT_5001(50)), 128},
		{new(DPT_5001(99.9)), 255},
		{new(DPT_5001(101)), 255},
		{new(DPT_5003(-1)), 0},
		{new(DPT_5003(180)), 128},
		{new(DPT_5003(320)), 227},
		{new(DPT_5003(359.9)), 255},
		{new(DPT_5003(361)), 255},
	}

	for _, tt := range tests {
		if got := tt.dpv.Pack()[1]; got != tt.want {
			t.Errorf("%T(%v): got %d, want %d", tt.dpv, tt.dpv, got, tt.want)
		}
	}
}
