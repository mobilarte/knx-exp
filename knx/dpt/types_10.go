// Copyright 2017 Ole Krüger.
// Copyright 2024 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"fmt"
)

// DPT_10001 represents DPT 10.001 (G) / DPT_TimeOfDay.
// Reference: 03_07_02, 3.11, page 41.
// Weekday is NOT a golang Weekday, but a KNX Day [0,...,7].
// It may be 0, indicating "no day" was provided.
// An invalid time is sent as 00:00:00 without a day.
type DPT_10001 struct {
	Weekday uint8
	Hour    uint8
	Minutes uint8
	Seconds uint8
}

func (d DPT_10001) Pack() []byte {
	var buf = []byte{0, 0, 0, 0}
	if d.IsValid() {
		buf[1] = d.Weekday<<5 | d.Hour&0x1F
		buf[2] = d.Minutes
		buf[3] = d.Seconds
	}

	return []byte(buf)
}

func (d *DPT_10001) Unpack(data []byte) error {
	if len(data) != 4 {
		return ErrInvalidLength
	}

	if data[2]&0xC0 != 0 || data[3]&0xC0 != 0 {
		return ErrBadReservedBits
	}

	d.Weekday = uint8(data[1] >> 5)
	d.Hour = uint8(data[1] & 0x1F)
	d.Minutes = uint8(data[2] & 0x3F)
	d.Seconds = uint8(data[3] & 0x3F)

	if !d.IsValid() {
		return ErrOutOfRange
	}

	return nil
}

func (d DPT_10001) Unit() string {
	return ""
}

// IsValid is necessary because Pack sends other values as 00:00:00, which a receiver cannot distinguish
// from midnight.
func (d DPT_10001) IsValid() bool {
	return (d.Weekday <= 7 && d.Hour <= 23 && d.Minutes <= 59 && d.Seconds <= 59)
}

func (d DPT_10001) String() string {
	weekday := []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	if 0 < d.Weekday && d.Weekday <= 7 {
		return fmt.Sprintf("%s %02d:%02d:%02d", weekday[d.Weekday-1], d.Hour, d.Minutes, d.Seconds)
	} else {
		return fmt.Sprintf("%02d:%02d:%02d", d.Hour, d.Minutes, d.Seconds)
	}
}
