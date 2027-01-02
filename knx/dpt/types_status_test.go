// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"testing"
)

// The messages have been derived from the formats in 03_07_02 and the KNX master data, not from Pack. Every
// field has a different value, so that swapped fields are noticed.
func TestStatusAndRoomControl(t *testing.T) {
	up := func(step uint8) DPT_3007 { return DPT_3007{C: true, StepCode: step} }
	down := func(step uint8) DPT_3007 { return DPT_3007{StepCode: step} }

	tests := []struct {
		name string
		want any
		data []byte
		text string
	}{
		{"4.001", DPT_4001('A'), []byte{0, 0x41}, "A"},
		{"4.002", DPT_4002('ü'), []byte{0, 0xFC}, "ü"},
		{"6.020", DPT_6020{StatusA: true, Mode: 0}, []byte{0, 0b10000_001}, "10000 mode 0"},
		{"6.020", DPT_6020{StatusB: true, StatusC: true, Mode: 1}, []byte{0, 0b01100_010}, "01100 mode 1"},
		{"6.020", DPT_6020{StatusD: true, StatusE: true, Mode: 2}, []byte{0, 0b00011_100}, "00011 mode 2"},
		{"21.106", DPT_21106(0b0110), []byte{0, 0x06}, "0110"},
		{"21.1010", DPT_211010(1), []byte{0, 0x01}, "00000001"},
		{"22.101", DPT_22101(1 << 8), []byte{0, 0x01, 0x00}, "000000100000000"},
		{"22.1000", DPT_221000(1<<5 | 1<<1), []byte{0, 0x00, 0x22}, "100010"},
		{"22.1010", DPT_221010(1 << 15), []byte{0, 0x80, 0x00}, "1000000000000000"},
		// The bit is 0 for an active scene.
		{"26.001", DPT_26001{Active: true, SceneNumber: 4}, []byte{0, 0x04}, "active 5"},
		{"26.001", DPT_26001{Active: false, SceneNumber: 63}, []byte{0, 0x7F}, "inactive 64"},
		// Output 1 is on, output 2 is off, and the others are not used.
		{"27.001", DPT_27001{On: 1, Valid: 3}, []byte{0, 0x00, 0x03, 0x00, 0x01},
			"0000000000000001 | 0000000000000011"},
		{"222.100", DPT_222100{Comfort: 21, Standby: 19, Economy: 17},
			[]byte{0, 0x0C, 0x1A, 0x07, 0x6C, 0x06, 0xA4}, "21.00 °C | 19.00 °C | 17.00 °C"},
		{"222.101", DPT_222101{Comfort: 1, Standby: -1, Economy: -2},
			[]byte{0, 0x00, 0x64, 0x87, 0x9C, 0x87, 0x38}, "1.00 K | -1.00 K | -2.00 K"},
		{"249.600", DPT_249600{TransitionTime: 2000, ColourTemperature: 2700, Brightness: 128,
			TransitionTimeValid: true}, []byte{0, 0x00, 0x14, 0x0A, 0x8C, 0x80, 0x04}, "2000 ms 2700 K 128 | 100"},
		{"249.600", DPT_249600{TransitionTime: 6553500, ColourTemperatureValid: true},
			[]byte{0, 0xFF, 0xFF, 0, 0, 0, 0x02}, "6553500 ms 0 K 0 | 010"},
		{"249.600", DPT_249600{BrightnessValid: true}, []byte{0, 0, 0, 0, 0, 0, 0x01}, "0 ms 0 K 0 | 001"},
		{"250.600", DPT_250600{ColourTemperature: up(3), Brightness: down(5), ColourTemperatureValid: true},
			[]byte{0, 0x0B, 0x05, 0x02}, "Increase by 3 | Decrease by 5 | 10"},
		{"252.600", DPT_252600{Red: up(1), Green: down(2), Blue: up(3), White: down(4), RedValid: true},
			[]byte{0, 0x09, 0x02, 0x0B, 0x04, 0x08}, "Increase by 1 | Decrease by 2 | Increase by 3 | Decrease by 4 | 1000"},
		{"252.600", DPT_252600{GreenValid: true, WhiteValid: true}, []byte{0, 0, 0, 0, 0, 0x05},
			"Break | Break | Break | Break | 0101"},
		{"253.600", DPT_253600{Saturation: up(1), Colour: down(2), Brightness: up(3), SaturationValid: true},
			[]byte{0, 0x09, 0x02, 0x0B, 0x04}, "Increase by 1 | Decrease by 2 | Increase by 3 | 100"},
		{"253.600", DPT_253600{ColourValid: true}, []byte{0, 0, 0, 0, 0x02}, "Break | Break | Break | 010"},
		{"254.600", DPT_254600{Red: up(1), Green: down(2), Blue: up(3)}, []byte{0, 0x09, 0x02, 0x0B},
			"Increase by 1 | Decrease by 2 | Increase by 3"},
		{"275.100", DPT_275100{Comfort: 21, Standby: 19, Economy: 17, BuildingProtection: 7},
			[]byte{0, 0x0C, 0x1A, 0x07, 0x6C, 0x06, 0xA4, 0x02, 0xBC}, "21.00 °C | 19.00 °C | 17.00 °C | 7.00 °C"},
		{"275.101", DPT_275101{Comfort: 1, Standby: -1, Economy: -2, BuildingProtection: 0},
			[]byte{0, 0x00, 0x64, 0x87, 0x9C, 0x87, 0x38, 0, 0}, "1.00 K | -1.00 K | -2.00 K | 0.00 K"},
	}

	for _, test := range tests {
		value, ok := Produce(test.name)
		if !ok {
			t.Fatalf("%s is not registered", test.name)
		}

		if err := value.Unpack(test.data); err != nil {
			t.Errorf("%s, % x: %v", test.name, test.data, err)
			continue
		}

		if got := reflect.ValueOf(value).Elem().Interface(); got != test.want {
			t.Errorf("%s, % x: got %+v, want %+v", test.name, test.data, got, test.want)
		}

		if got := value.Pack(); !bytes.Equal(got, test.data) {
			t.Errorf("%s, %v: got % x, want % x", test.name, value, got, test.data)
		}

		if got := value.String(); got != test.text {
			t.Errorf("%s: got %q, want %q", test.name, got, test.text)
		}
	}
}

// Pack sends reserved bits as 0, and replaces values that are not supported.
func TestStatusAndRoomControl_PackInvalid(t *testing.T) {
	tests := []struct {
		value Datapoint
		want  []byte
	}{
		{new(DPT_4001(0xFC)), []byte{0, ' '}},
		{&DPT_6020{Mode: 9}, []byte{0, 0x04}},
		{new(DPT_21001(0xFF)), []byte{0, 0x1F}},
		{new(DPT_21002(0xFF)), []byte{0, 0x07}},
		{new(DPT_21601(0xFF)), []byte{0, 0x7F}},
		{new(DPT_22100(0xFFFF)), []byte{0, 0, 0xFF}},
		{new(DPT_221000(0xFFFF)), []byte{0, 0, 0x36}},
		{&DPT_26001{Active: true, SceneNumber: 200}, []byte{0, 63}},
		{&DPT_222100{Comfort: -300, Standby: 1e9}, []byte{0, 0xA1, 0x56, 0x7F, 0xFE, 0, 0}},
		{&DPT_249600{TransitionTime: -1}, []byte{0, 0, 0, 0, 0, 0, 0}},
		{&DPT_254600{Green: DPT_3007{StepCode: 0xFF}}, []byte{0, 0, 7, 0}},
	}

	for _, test := range tests {
		if got := test.value.Pack(); !bytes.Equal(got, test.want) {
			t.Errorf("%T(%v): got % x, want % x", test.value, test.value, got, test.want)
		}
	}
}

// 7FFFh denotes that only this setpoint is not valid.
func TestSetpoints_InvalidField(t *testing.T) {
	data := []byte{0, 0x0C, 0x1A, 0x7F, 0xFF, 0x06, 0xA4}

	var value DPT_222100
	if err := value.Unpack(data); err != nil {
		t.Fatal(err)
	}

	if value.Comfort != 21 || !math.IsNaN(float64(value.Standby)) || value.Economy != 17 {
		t.Errorf("Got %v", value)
	}

	if got := value.Pack(); !bytes.Equal(got, data) {
		t.Errorf("Got % x, want % x", got, data)
	}
}

// The previous value is kept if the message is rejected, even if the error is in the last field.
func TestStatusAndRoomControl_Errors(t *testing.T) {
	tests := []struct {
		value Datapoint
		data  []byte
		want  error
	}{
		{new(DPT_4001('A')), []byte{0, 0x80}, ErrBadReservedBits},
		{&DPT_6020{Mode: 1}, []byte{0, 0x00}, ErrOutOfRange},
		{&DPT_6020{Mode: 1}, []byte{0, 0x03}, ErrOutOfRange},
		{new(DPT_21001(1)), []byte{0, 0xFF}, ErrBadReservedBits},
		{new(DPT_22100(1)), []byte{0, 0x01, 0x00}, ErrBadReservedBits},
		{&DPT_26001{SceneNumber: 1}, []byte{0, 0x80}, ErrBadReservedBits},
		{&DPT_27001{On: 1}, []byte{0, 0, 0, 0}, ErrInvalidLength},
		{&DPT_222100{Comfort: 1}, []byte{0, 0, 0, 0, 0, 0xF8, 0}, ErrOutOfRange},
		{&DPT_222100{Comfort: 1}, []byte{0, 0, 0, 0, 0}, ErrInvalidLength},
		{&DPT_249600{Brightness: 1}, []byte{0, 0, 0, 0, 0, 0, 0x08}, ErrBadReservedBits},
		{&DPT_249600{Brightness: 1}, []byte{0, 0, 0}, ErrInvalidLength},
		{&DPT_250600{BrightnessValid: true}, []byte{0, 0, 0x10, 0}, ErrBadReservedBits},
		{&DPT_250600{BrightnessValid: true}, []byte{0, 0, 0}, ErrInvalidLength},
		{&DPT_252600{RedValid: true}, []byte{0, 0, 0, 0, 0x10, 0}, ErrBadReservedBits},
		{&DPT_253600{ColourValid: true}, []byte{0, 0, 0, 0, 0x08}, ErrBadReservedBits},
		{&DPT_254600{Red: DPT_3007{StepCode: 1}}, []byte{0, 0, 0, 0x10}, ErrBadReservedBits},
		{&DPT_254600{Red: DPT_3007{StepCode: 1}}, []byte{0, 0, 0, 0, 0}, ErrInvalidLength},
	}

	for _, test := range tests {
		before := test.value.String()

		if err := test.value.Unpack(test.data); !errors.Is(err, test.want) {
			t.Errorf("%T, % x: got error %v, want %v", test.value, test.data, err, test.want)
		}

		if after := test.value.String(); after != before {
			t.Errorf("%T, % x: the value has changed from %s to %s", test.value, test.data, before, after)
		}
	}
}
