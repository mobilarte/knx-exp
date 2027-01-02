// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"testing"
)

// Test DPT 8.xxx (V16)
func TestDPT_8(t *testing.T) {
	type DPT8 struct {
		Dpv       DatapointValue
		Min       int16
		MinStr    string
		Middle    int16
		MiddleStr string
		Max       int16
		MaxStr    string
	}

	var types_8 = []DPT8{
		{new(DPT_8001), -32768, "-32768 pulses", 0, "0 pulses", 32767, "32767 pulses"},
		{new(DPT_8003), -32768, "-327680 ms", 0, "0 ms", 32767, "327670 ms"},
		{new(DPT_8004), -32768, "-3276800 ms", 0, "0 ms", 32767, "3276700 ms"},
		{new(DPT_8010), -32768, "-327.68 %", 0, "0.00 %", 32766, "327.66 %"},
		{new(DPT_8012), -32768, "-32768 m", 0, "0 m", 32767, "32767 m"},
	}
	for _, e := range types_8 {
		src := e.Dpv
		if fmt.Sprintf("%s", src) != e.MiddleStr {
			t.Errorf("%#v has wrong default (0) value [%v]. Should be [%s].", e.Dpv, e.Dpv, e.MiddleStr)
		}

		err := e.Dpv.Unpack(packV16(e.Min))
		if err != nil {
			t.Errorf("%v", err)
		}

		if fmt.Sprintf("%s", e.Dpv) != e.MinStr {
			t.Errorf("%#v has wrong smallest value [%v]. Should be [%s].", e.Dpv, e.Dpv, e.MinStr)
		}

		err = e.Dpv.Unpack(packV16(e.Max))
		if err != nil {
			t.Errorf("%v", err)
		}

		if fmt.Sprintf("%s", e.Dpv) != e.MaxStr {
			t.Errorf("%#v has wrong largest value [%v]. Should be [%s].", e.Dpv, e.Dpv, e.MaxStr)
		}
	}
}

func TestDPT_8_Pack(t *testing.T) {
	tests := []struct {
		dpv  DatapointValue
		want int16
	}{
		{new(DPT_8003(10)), 1},
		{new(DPT_8003(-10)), -1},
		{new(DPT_8003(16)), 2},
		{new(DPT_8003(327670)), 32767},
		{new(DPT_8003(1e9)), 32767},
		{new(DPT_8003(-1e9)), -32768},
		{new(DPT_8003(math.NaN())), 0},
		{new(DPT_8004(100)), 1},
		{new(DPT_8004(-3276800)), -32768},
		{new(DPT_8004(1e9)), 32767},
		{new(DPT_8010(0.29)), 29},
		{new(DPT_8010(-0.29)), -29},
		{new(DPT_8010(327.67)), 32766},
		{new(DPT_8010(1000)), 32766},
		{new(DPT_8010(-1000)), -32768},
		{new(DPT_8010(math.NaN())), 32767},
	}

	for _, tt := range tests {
		if got := tt.dpv.Pack(); !bytes.Equal(got, packV16(tt.want)) {
			t.Errorf("%T(%v): got % X, want % X", tt.dpv, tt.dpv, got, packV16(tt.want))
		}
	}
}

// Every value that can be received must survive a round trip.
func TestDPT_8_RoundTrip(t *testing.T) {
	for _, dpv := range []DatapointValue{new(DPT_8003), new(DPT_8004), new(DPT_8010)} {
		for raw := math.MinInt16; raw < math.MaxInt16; raw++ {
			data := packV16(int16(raw))

			if err := dpv.Unpack(data); err != nil {
				t.Fatalf("%T: %d: %v", dpv, raw, err)
			}

			if got := dpv.Pack(); !bytes.Equal(got, data) {
				t.Fatalf("%T: %d: got % X, want % X", dpv, raw, got, data)
			}
		}
	}
}

func TestDPT_8010_InvalidData(t *testing.T) {
	var value DPT_8010
	if err := value.Unpack([]byte{0, 0x7F, 0xFF}); !errors.Is(err, ErrInvalidData) {
		t.Errorf("Got error %v, want %v", err, ErrInvalidData)
	}
}
