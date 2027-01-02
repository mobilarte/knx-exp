// Copyright 2024 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"strings"
	"time"
)

// DPT_19001 represents DPT 19.001 (G) / DPT_DateTime.
// Reference: 03_07_02, 3.20, page 50.
// Pack derives the day of week, the working day and the summer time from Date, unless they are set
// otherwise. Unpack returns Date in UTC. The parts that are marked as not valid by NY, ND or NT are
// replaced by those of 0000-01-01 00:00:00.
type DPT_19001 struct {
	Date time.Time
	// SP24 marks the time 24:00:00, the end of the day given by Date. The time of Date is ignored then,
	// and Unpack sets it to 00:00:00. To get the point in time, add one day. If Date is not set, only
	// the time is sent. This is used to define time ranges, such as 00:00:00 to 24:00:00.
	SP24 bool
	// F is set if the date or time is corrupted. Unpack then accepts values that are out of range.
	F bool
	// WD marks a working day. Pack also sends this for Monday to Friday, unless Holiday is set.
	WD   bool
	NWD  bool
	NY   bool
	ND   bool
	NDOW bool
	NT   bool
	// SUTI marks summer time. Pack also sends this if Date is in daylight saving time.
	SUTI bool
	CLQ  bool
	SRC  bool
	// Holiday marks a day from Monday to Friday that is not a working day.
	Holiday bool
	// DayOfWeek ranges from 1 (Monday) to 7 (Sunday). If it is 0, Pack derives it from Date. Unpack
	// returns 0 if the day is not given or any day is meant.
	DayOfWeek uint8
}

// isoWeekday returns 1 for Monday to 7 for Sunday.
func isoWeekday(date time.Time) uint8 {
	if day := uint8(date.Weekday()); day != 0 {
		return day
	}

	return 7
}

func (d DPT_19001) Pack() []byte {
	var buf = make([]byte, 9)

	if d.isEndOfDayOnly() {
		// There is no date to send.
		d.NY, d.ND, d.NDOW = true, true, true
		d.WD = false
		buf[4] = 24
	} else {
		year := d.Date.Year()
		if year < 1900 || year > 2155 {
			year = 1900
		}

		buf[1] = uint8(year - 1900)
		buf[2] = uint8(d.Date.Month())
		buf[3] = uint8(d.Date.Day())

		weekday := d.weekday()
		d.WD = !d.Holiday && (d.WD || (weekday >= 1 && weekday <= 5))

		if d.SP24 {
			buf[4] = weekday<<5 | 24
		} else {
			buf[4] = weekday<<5 | uint8(d.Date.Hour())
			buf[5] = uint8(d.Date.Minute())
			buf[6] = uint8(d.Date.Second())
		}
	}

	if d.F {
		buf[7] |= 0x80
	}

	if d.WD {
		buf[7] |= 0x40
	}

	if d.NWD {
		buf[7] |= 0x20
	}

	if d.NY {
		buf[7] |= 0x10
	}

	if d.ND {
		buf[7] |= 0x08
	}

	if d.NDOW {
		buf[7] |= 0x04
	}

	if d.NT {
		buf[7] |= 0x02
	}

	if d.SUTI || d.Date.IsDST() {
		buf[7] |= 0x01
	}

	if d.CLQ {
		buf[8] |= 0x80
	}

	if d.SRC {
		buf[8] |= 0x40
	}

	return buf
}

func (d *DPT_19001) Unpack(data []byte) error {
	if len(data) != 9 {
		return ErrInvalidLength
	}

	// The notes of the specification explicitly demand this check for the last byte.
	if data[2]&0xF0 != 0 || data[3]&0xE0 != 0 || data[5]&0xC0 != 0 || data[6]&0xC0 != 0 || data[8]&0x3F != 0 {
		return ErrBadReservedBits
	}

	value := DPT_19001{
		F:    data[7]&0x80 != 0,
		WD:   data[7]&0x40 != 0,
		NWD:  data[7]&0x20 != 0,
		NY:   data[7]&0x10 != 0,
		ND:   data[7]&0x08 != 0,
		NDOW: data[7]&0x04 != 0,
		NT:   data[7]&0x02 != 0,
		SUTI: data[7]&0x01 != 0,
		CLQ:  data[8]&0x80 != 0,
		SRC:  data[8]&0x40 != 0,
	}

	// Like in the package time, a missing year is 0, which is a leap year.
	year, month, day := 0, 1, 1
	if !value.NY {
		year = int(data[1]) + 1900
	}

	if !value.ND {
		m, d := int(data[2]&0xF), int(data[3]&0x1F)

		// The package time would silently change an invalid date.
		date := time.Date(year, time.Month(m), d, 0, 0, 0, 0, time.UTC)
		if int(date.Month()) == m && date.Day() == d {
			month, day = m, d
		} else if !value.F {
			return ErrOutOfRange
		}
	}

	hour, minutes, seconds := 0, 0, 0

	if !value.NT {
		h, m, s := int(data[4]&0x1F), int(data[5]&0x3F), int(data[6]&0x3F)

		switch {
		case h == 24 && m == 0 && s == 0:
			// In the package time, this would be the next day.
			value.SP24 = true
		case h <= 23 && m <= 59 && s <= 59:
			hour, minutes, seconds = h, m, s
		case !value.F || h == 24:
			// Messages with hour 24 and other minutes or seconds have to be ignored.
			return ErrOutOfRange
		}
	}

	value.Date = time.Date(year, time.Month(month), day, hour, minutes, seconds, 0, time.UTC)

	if !value.NDOW {
		value.DayOfWeek = data[4] >> 5
	}

	// Pack has to be told if the message says otherwise.
	weekday := value.weekday()
	value.Holiday = !value.NWD && !value.WD && weekday >= 1 && weekday <= 5

	*d = value

	return nil
}

func (d DPT_19001) Unit() string {
	return ""
}

// IsValid checks the year and the day of week, because Pack cannot send others: the year is stored in 8
// bits with an offset of 1900, and the day of week is 1 to 7, or 0 for any day.
func (d DPT_19001) IsValid() bool {
	year := d.Date.Year()

	return d.DayOfWeek <= 7 && (d.isEndOfDayOnly() || d.NY || (year >= 1900 && year <= 2155))
}

// String returns the valid parts of the date and time. The day of week is only included if there is no
// date.
func (d DPT_19001) String() string {
	if d.isEndOfDayOnly() {
		return "24:00:00"
	}

	var parts []string

	switch {
	case !d.NY && !d.ND:
		parts = append(parts, d.Date.Format("2006/01/02"))
	case !d.ND:
		parts = append(parts, d.Date.Format("01/02"))
	case !d.NY:
		parts = append(parts, d.Date.Format("2006"))
	}

	if day := d.weekday(); d.ND && !d.NDOW && day != 0 {
		parts = append(parts, time.Weekday(day%7).String())
	}

	switch {
	case d.NT:
	case d.SP24:
		parts = append(parts, "24:00:00")
	default:
		parts = append(parts, d.Date.Format("15:04:05"))
	}

	return strings.Join(parts, " ")
}

// isEndOfDayOnly returns true for the time 24:00:00 if Date is not set.
func (d DPT_19001) isEndOfDayOnly() bool {
	return d.SP24 && !d.NY && d.Date.Year() < 1900
}

// weekday returns the day of week to be sent, or 0 if it is unknown.
func (d DPT_19001) weekday() uint8 {
	if d.DayOfWeek != 0 {
		return d.DayOfWeek & 0x7
	}

	// Without a date, there is nothing to derive the day from.
	if d.Date.Year() < 1900 {
		return 0
	}

	return isoWeekday(d.Date)
}
