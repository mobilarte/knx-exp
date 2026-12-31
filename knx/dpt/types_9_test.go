// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"testing"
)

// Test DPT 9.00x (F16)
func TestDPT_9001(t *testing.T) {
	type DPT9 struct {
		Dpv       DatapointValue
		Min       float64
		MinStr    string
		Middle    float64
		MiddleStr string
		Max       float64
		MaxStr    string
	}

	// The smallest values of 9.001 and 9.027 cannot be represented. Some devices send the next lower
	// value instead, which is corrected when unpacking.
	var types_9 = []DPT9{
		{new(DPT_9001), 20.48, "20.48 °C", 0, "0.00 °C", 670433.28, "670433.28 °C"},
		{new(DPT_9001), -273.12, "-273.00 °C", 0, "0.00 °C", 670433.28, "670433.28 °C"},
		{new(DPT_9002), -671088.64, "-671088.64 K", 0, "0.00 K", 670433.28, "670433.28 K"},
		{new(DPT_9003), -671088.64, "-671088.64 K/h", 0, "0.00 K/h", 670433.28, "670433.28 K/h"},
		{new(DPT_9004), 0, "0.00 lx", 0, "0.00 lx", 670433.28, "670433.28 lx"},
		{new(DPT_9005), 0, "0.00 m/s", 0, "0.00 m/s", 670433.28, "670433.28 m/s"},
		{new(DPT_9006), 0, "0.00 Pa", 0, "0.00 Pa", 670433.28, "670433.28 Pa"},
		{new(DPT_9007), 0, "0.00 %", 0, "0.00 %", 670433.28, "670433.28 %"},
		{new(DPT_9008), 0, "0.00 ppm", 0, "0.00 ppm", 670433.28, "670433.28 ppm"},
		{new(DPT_9009), -671088.64, "-671088.64 m³/h", 0, "0.00 m³/h", 670433.28, "670433.28 m³/h"},
		{new(DPT_9010), -671088.64, "-671088.64 s", 0, "0.00 s", 670433.28, "670433.28 s"},
		{new(DPT_9011), -671088.64, "-671088.64 ms", 0, "0.00 ms", 670433.28, "670433.28 ms"},
		{new(DPT_9020), -671088.64, "-671088.64 mV", 0, "0.00 mV", 670433.28, "670433.28 mV"},
		{new(DPT_9021), -671088.64, "-671088.64 mA", 0, "0.00 mA", 670433.28, "670433.28 mA"},
		{new(DPT_9022), -671088.64, "-671088.64 W/m²", 0, "0.00 W/m²", 670433.28, "670433.28 W/m²"},
		{new(DPT_9023), -671088.64, "-671088.64 K/%", 0, "0.00 K/%", 670433.28, "670433.28 K/%"},
		{new(DPT_9024), -671088.64, "-671088.64 kW", 0, "0.00 kW", 670433.28, "670433.28 kW"},
		{new(DPT_9025), -671088.64, "-671088.64 l/h", 0, "0.00 l/h", 670433.28, "670433.28 l/h"},
		{new(DPT_9026), -671088.64, "-671088.64 l/m²", 0, "0.00 l/m²", 670433.28, "670433.28 l/m²"},
		{new(DPT_9027), -459.84, "-459.60 °F", 0, "0.00 °F", 670433.28, "670433.28 °F"},
		{new(DPT_9028), 0, "0.00 km/h", 0, "0.00 km/h", 670433.28, "670433.28 km/h"},
		{new(DPT_9029), 0, "0.00 g/m³", 0, "0.00 g/m³", 670433.28, "670433.28 g/m³"},
		{new(DPT_9030), 0, "0.00 μg/m³", 0, "0.00 μg/m³", 670433.28, "670433.28 μg/m³"},
		{new(DPT_9031), 0, "0.00", 0, "0.00", 670433.28, "670433.28"},
	}

	for _, e := range types_9 {
		src := e.Dpv
		if fmt.Sprintf("%s", src) != e.MiddleStr {
			t.Errorf("%#v has wrong default (0) value [%v]. Should be [%s].", e.Dpv, e.Dpv, e.MiddleStr)
		}

		err := e.Dpv.Unpack(packF16(e.Min))
		if err != nil {
			t.Errorf("%v", err)
		}

		if fmt.Sprintf("%s", e.Dpv) != e.MinStr {
			t.Errorf("%#v has wrong smallest value [%v]. Should be [%s].", e.Dpv, e.Dpv, e.MinStr)
		}

		err = e.Dpv.Unpack(packF16(e.Max))
		if err != nil {
			t.Errorf("%v", err)
		}

		if fmt.Sprintf("%s", e.Dpv) != e.MaxStr {
			t.Errorf("%#v has wrong largest value [%v]. Should be [%s].", e.Dpv, e.Dpv, e.MaxStr)
		}
	}
}

func TestPackF16(t *testing.T) {
	tests := []struct {
		value float64
		want  []byte
	}{
		{0, []byte{0, 0x00, 0x00}},
		{0.01, []byte{0, 0x00, 0x01}},
		{-0.01, []byte{0, 0x87, 0xFF}},
		{20.47, []byte{0, 0x07, 0xFF}},
		{-20.48, []byte{0, 0x80, 0x00}},
		// Truncation would lead to 0.28.
		{0.29, []byte{0, 0x00, 0x1D}},
		// Tiny negative values are zero, not -20.48.
		{-2.8e-17, []byte{0, 0x00, 0x00}},
		{-0.004, []byte{0, 0x00, 0x00}},
		{-0.006, []byte{0, 0x87, 0xFF}},
		// Rounding up requires a larger exponent.
		{20.476, []byte{0, 0x0C, 0x00}},
		{40.95, []byte{0, 0x14, 0x00}},
		// Limits.
		{670433.28, []byte{0, 0x7F, 0xFE}},
		{math.Inf(1), []byte{0, 0x7F, 0xFE}},
		{-671088.64, []byte{0, 0xF8, 0x00}},
		{math.Inf(-1), []byte{0, 0xF8, 0x00}},
		{math.NaN(), []byte{0, 0x7F, 0xFF}},
	}

	for _, tt := range tests {
		if got := packF16(tt.value); !bytes.Equal(got, tt.want) {
			t.Errorf("packF16(%v) = % X, want % X", tt.value, got, tt.want)
		}
	}

	var value float64
	if err := unpackF16(packF16(math.NaN()), &value); !errors.Is(err, ErrInvalidData) {
		t.Errorf("Unpacking NaN: got error %v, want %v", err, ErrInvalidData)
	}
}

// Every value that can be received must survive a round trip.
func TestF16_RoundTrip(t *testing.T) {
	for raw := range 0x10000 {
		var want, got float64

		if err := unpackF16([]byte{0, byte(raw >> 8), byte(raw)}, &want); err != nil {
			continue
		}

		if err := unpackF16(packF16(want), &got); err != nil {
			t.Fatalf("%#04x: %v", raw, err)
		}

		if got != want {
			t.Fatalf("%#04x: got %v, want %v", raw, got, want)
		}
	}
}

// The error must not exceed half a step of the smallest suitable exponent.
func TestF16_Precision(t *testing.T) {
	for value := -670000.0; value < 670000; value += 7.13 {
		var got float64

		if err := unpackF16(packF16(value), &got); err != nil {
			t.Fatalf("%v: %v", value, err)
		}

		step := 0.01
		for math.Abs(value) > 20.48*step/0.01 {
			step *= 2
		}

		if math.Abs(got-value) > step/2+1e-9 {
			t.Fatalf("%v: got %v, step is %v", value, got, step)
		}
	}
}

// Only 0x7FFF denotes invalid data.
func TestF16_InvalidData(t *testing.T) {
	var value float64

	if err := unpackF16([]byte{0, 0x7F, 0xFF}, &value); !errors.Is(err, ErrInvalidData) {
		t.Errorf("0x7FFF: got error %v, want %v", err, ErrInvalidData)
	}

	if err := unpackF16([]byte{0, 0xFF, 0xFF}, &value); err != nil || value != -327.68 {
		t.Errorf("0xFFFF: got %v and error %v, want -327.68", value, err)
	}
}

func TestDPT_9_Minimum(t *testing.T) {
	tests := []struct {
		dpv  DatapointValue
		want float64
	}{
		{new(DPT_9001(-272.96)), -272.96},
		{new(DPT_9001(-273)), -272.96},
		{new(DPT_9001(-1000)), -272.96},
		{new(DPT_9001(math.Inf(-1))), -272.96},
		{new(DPT_9009(-10)), -10},
		{new(DPT_9009(-1e6)), -671088.64},
		{new(DPT_9027(-459.52)), -459.52},
		{new(DPT_9027(-459.6)), -459.52},
		{new(DPT_9027(-1000)), -459.52},
	}

	for _, tt := range tests {
		var got float64

		if err := unpackF16(tt.dpv.Pack(), &got); err != nil || got != tt.want {
			t.Errorf("%T(%v): got %v and error %v, want %v", tt.dpv, tt.dpv, got, err, tt.want)
		}
	}

	// Lower values are errors.
	for _, dpv := range []DatapointValue{new(DPT_9001), new(DPT_9027)} {
		if err := dpv.Unpack(packF16(-500.0)); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("%T: got error %v, want %v", dpv, err, ErrOutOfRange)
		}
	}
}
