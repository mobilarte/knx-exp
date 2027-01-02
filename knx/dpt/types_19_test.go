// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"testing"
	"time"
)

func TestDPT_19001(t *testing.T) {
	var src, dst DPT_19001

	// Default, simply fill in time
	src.Date = time.Now()
	buf := src.Pack()

	err := dst.Unpack(buf)
	if err != nil {
		t.Errorf("Unpacking error")
	}

	if src.Date.Format("2006/01/02 15:04:05") != dst.String() {
		t.Errorf("Unexpected unpacking. Expected [%s], received [%s].", src.Date.Format("2006/01/02 15:04:05"), dst.String())
	}

	// A non-existent date, which golang will fix!
	src.Date = time.Date(2022, 2, 30, 24, 0, 1, 0, time.UTC)
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Unpacking error")
	}

	// Date with hour=24, but with non-zero minutes/seconds (byte 6, 7)!
	// 2022/06/07 24:01:01
	buf = []byte{0x00, 0x7a, 0x06, 0x08, 0x78, 0x01, 0x01, 0x40, 0x00}

	err = dst.Unpack(buf)
	if err == nil {
		t.Errorf("Unpacking error, when hour = 24, minutes = seconds = 0!")
	}

	// Test attribute manual and default settings
	src.Date = time.Now()
	src.SRC = true
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Unpacking error")
	}

	if !dst.SRC {
		t.Errorf("Unpack SRC attribute error")
	}

	if src.Date.IsDST() != dst.SUTI {
		t.Errorf("Summertime setting wrong")
	}

	// With time only
	src.Date = time.Now()
	src.NY = true
	src.ND = true
	src.NDOW = true
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Unpacking error")
	}

	if src.Date.Format("15:04:05") != dst.String() {
		t.Errorf("Error in time only")
	}

	// Date without time
	src = DPT_19001{}
	src.Date = time.Now()
	src.NT = true
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Unpacking error")
	}

	if src.Date.Format("2006/01/02") != dst.String() {
		t.Errorf("Error in date only")
	}

	// Date with time only as 24:00:00
	src = DPT_19001{}
	src.SP24 = true
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Unpacking error")
	}

	if dst.String() != "24:00:00" {
		t.Errorf("Error in special time 24:00:00")
	}

	// Date with time only, as 00:00:00
	src = DPT_19001{}
	src.Date = time.Date(2022, 01, 01, 0, 0, 0, 0, time.UTC)
	src.NY = true
	src.ND = true
	src.NDOW = true
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Unpacking error")
	}

	if dst.String() != "00:00:00" {
		t.Errorf("Error in special time 00:00:00")
	}
}

// referenceFields19001 reads the fields of a message bit by bit, without the package time. This is the
// way DPT_19001 of github.com/chr-fritz/knx-go works. It returns false if a valid part is out of range.
func referenceFields19001(data []byte) (year, month, day, hour, minute, second int, ok bool) {
	year, month, day = int(data[1])+1900, int(data[2]&0xF), int(data[3]&0x1F)
	hour, minute, second = int(data[4]&0x1F), int(data[5]&0x3F), int(data[6]&0x3F)

	ok = true

	if data[7]&0x08 == 0 {
		// Without a year, 29 February is accepted.
		leap := data[7]&0x10 != 0 || (year%4 == 0 && (year%100 != 0 || year%400 == 0))
		days := []int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31, 0, 0, 0}[month]
		if month == 2 && leap {
			days = 29
		}

		ok = day >= 1 && day <= days
	}

	if data[7]&0x02 == 0 {
		ok = ok && ((hour <= 23 && minute <= 59 && second <= 59) || (hour == 24 && minute == 0 && second == 0))
	}

	return
}

// checkFields19001 compares the result of Unpack with the fields of the message.
func checkFields19001(t *testing.T, data []byte) {
	t.Helper()

	var d DPT_19001

	err := d.Unpack(data)
	year, month, day, hour, minute, second, ok := referenceFields19001(data)

	if !ok {
		if err != ErrOutOfRange {
			t.Fatalf("% x: got error %v, want %v", data, err, ErrOutOfRange)
		}

		return
	}

	if err != nil {
		t.Fatalf("% x: unexpected error %v", data, err)
	}

	flags := []bool{d.F, d.WD, d.NWD, d.NY, d.ND, d.NDOW, d.NT, d.SUTI}
	for i, flag := range flags {
		if flag != (data[7]&(0x80>>i) != 0) {
			t.Fatalf("% x: flag %d is %v", data, i, flag)
		}
	}

	if d.CLQ != (data[8]&0x80 != 0) || d.SRC != (data[8]&0x40 != 0) {
		t.Fatalf("% x: got CLQ %v and SRC %v", data, d.CLQ, d.SRC)
	}

	if !d.NY && d.Date.Year() != year {
		t.Fatalf("% x: got year %d, want %d", data, d.Date.Year(), year)
	}

	if !d.ND && (int(d.Date.Month()) != month || d.Date.Day() != day) {
		t.Fatalf("% x: got date %v, want month %d, day %d", data, d.Date, month, day)
	}

	if !d.NDOW && d.DayOfWeek != data[4]>>5 {
		t.Fatalf("% x: got day of week %d, want %d", data, d.DayOfWeek, data[4]>>5)
	}

	if !d.NT {
		got := d.Date.Hour()
		if d.SP24 && got == 0 {
			got = 24
		}

		if got != hour || d.Date.Minute() != minute || d.Date.Second() != second {
			t.Fatalf("% x: got time %v (SP24 %v), want %d:%d:%d", data, d.Date, d.SP24, hour, minute, second)
		}
	}
}

// The messages of the tests in github.com/chr-fritz/knx-go. The first one was encoded by the KNX
// integration of Home Assistant.
func TestDPT_19001_Reference(t *testing.T) {
	messages := [][]byte{
		{0, 126, 12, 30, 114, 30, 15, 0x40, 0x80},
		{0, 126, 12, 30, 114, 30, 15, 0xFF, 0xC0},
		// Lowest and highest values
		{0, 0, 1, 1, 0, 0, 0, 0, 0},
		{0, 255, 12, 31, 0xF7, 59, 59, 0, 0},
		// End of the day
		{0, 126, 12, 30, 24, 0, 0, 0, 0},
		{0, 126, 12, 30, 24, 0, 1, 0, 0},
		{0, 126, 12, 30, 24, 1, 0, 0, 0},
		// Leap days
		{0, 128, 2, 29, 0, 0, 0, 0, 0},
		{0, 126, 2, 29, 18, 30, 15, 0, 0},
		{0, 200, 2, 29, 18, 30, 15, 0, 0},
		// Out of range
		{0, 126, 0, 30, 18, 30, 15, 0, 0},
		{0, 126, 13, 30, 18, 30, 15, 0, 0},
		{0, 126, 12, 0, 18, 30, 15, 0, 0},
		{0, 126, 4, 31, 18, 30, 15, 0, 0},
		{0, 126, 12, 30, 25, 0, 0, 0, 0},
		{0, 126, 12, 30, 18, 60, 15, 0, 0},
		{0, 126, 12, 30, 18, 30, 60, 0, 0},
		// Absent parts
		{0, 126, 0, 0, 18, 30, 15, 0x08, 0},
		{0, 126, 0, 0, 25, 0, 0, 0x08, 0},
		{0, 126, 12, 30, 0x7F, 63, 63, 0x02, 0},
		{0, 126, 13, 30, 18, 30, 15, 0x02, 0},
		{0, 126, 2, 29, 18, 30, 15, 0x10, 0},
		{0, 126, 2, 30, 18, 30, 15, 0x10, 0},
		{0, 126, 13, 30, 18, 30, 15, 0x10, 0},
		{0, 126, 2, 29, 25, 0, 0, 0x10, 0},
	}

	for i := range 8 {
		messages = append(messages, []byte{0, 126, 12, 30, 114, 30, 15, 0x80 >> i, 0})
	}

	for _, data := range messages {
		checkFields19001(t, data)
	}

	for _, length := range []int{0, 1, 8, 10} {
		if err := new(DPT_19001).Unpack(make([]byte, length)); err != ErrInvalidLength {
			t.Errorf("%d bytes: got error %v, want %v", length, err, ErrInvalidLength)
		}
	}
}

// Compares every date, also at the end of the day, and every time.
func TestDPT_19001_AllDatesAndTimes(t *testing.T) {
	for i := range 1 << 17 {
		year, month, day := byte(i>>9), byte(i>>5&0xF), byte(i&0x1F)

		for _, flags := range []byte{0, 0x10} {
			checkFields19001(t, []byte{0, year, month, day, 12, 30, 15, flags, 0})
			checkFields19001(t, []byte{0, year, month, day, 24, 0, 0, flags, 0})
		}

		hour, minute, second := byte(i>>12), byte(i>>6&0x3F), byte(i&0x3F)
		checkFields19001(t, []byte{0, 126, 12, 31, hour, minute, second, 0, 0})
	}
}
