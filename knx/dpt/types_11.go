// Copyright 2017 Ole Krüger.
// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"fmt"
	"time"
)

// DPT_11001 represents DPT 11.001 (G) / DPT_Date.
// Reference: 03_07_02, 3.12, page 41.
// Valid years are limited to 1990 - 2089 for the Year field.
// An invalid date is sent as zeros, which Unpack rejects with ErrOutOfRange.
type DPT_11001 struct {
	Year  uint16
	Month uint8
	Day   uint8
}

func (d DPT_11001) Pack() []byte {
	var buf = []byte{0, 0, 0, 0}

	if d.Year >= 1990 && d.Year <= 2089 && d.IsValid() {
		buf[1] = d.Day & 0x1F
		buf[2] = d.Month & 0xF

		if d.Year < 2000 {
			buf[3] = uint8(d.Year - 1900)
		} else {
			buf[3] = uint8(d.Year - 2000)
		}
	}

	buf[3] &= 0x7F

	return buf
}

func (d *DPT_11001) Unpack(data []byte) error {
	if len(data) != 4 {
		return ErrInvalidLength
	}

	if data[1]&0xE0 != 0 || data[2]&0xF0 != 0 || data[3]&0x80 != 0 {
		return ErrBadReservedBits
	}

	d.Day = uint8(data[1] & 0x1F)
	d.Month = uint8(data[2] & 0xF)
	d.Year = uint16(data[3] & 0x7F)

	if d.Year > 99 {
		return ErrOutOfRange
	}

	if d.Year >= 90 {
		d.Year += 1900
	} else {
		d.Year += 2000
	}

	if !d.IsValid() {
		return ErrOutOfRange
	}

	return nil
}

func (d DPT_11001) Unit() string {
	return ""
}

// IsValid checks the calendar including leap years, because Pack sends other dates as zeros. The year has
// two digits only, 90 to 99 are 1990 to 1999, and 0 to 89 are 2000 to 2089.
func (d DPT_11001) IsValid() bool {
	tm := time.Date(int(d.Year), time.Month(d.Month), int(d.Day), 0, 0, 0, 0, time.UTC)
	if tm.Year() < 1990 || tm.Year() > 2089 {
		return false
	} else {
		return (int(d.Year) == tm.Year() && d.Month == uint8(tm.Month()) && int(d.Day) == tm.Day())
	}
}

func (d DPT_11001) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}
