// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestVarStringLength(t *testing.T) {
	for _, length := range []int{252, 253, 254, 300} {
		text := strings.Repeat("ü", length)
		data := DPT_24001(text).Pack()

		if want := min(length, 253) + 2; len(data) != want || data[want-1] != 0 {
			t.Errorf("24.001 with %d characters: got %d bytes, want %d", length, len(data), want)
		}

		if valid := DPT_24001(text).IsValid(); valid != (length <= 253) {
			t.Errorf("24.001 with %d characters: IsValid() = %t", length, valid)
		}
	}

	// The limit is at every position of the last character.
	for _, char := range []string{"a", "ü", "你", "😀"} {
		for offset := range 4 {
			text := strings.Repeat("x", offset) + strings.Repeat(char, 300/len(char))
			data := DPT_28001(text).Pack()

			var dst DPT_28001
			if err := dst.Unpack(data); err != nil {
				t.Fatal(err)
			}

			if len(dst) > 253 || len(dst) <= 253-len(char) {
				t.Errorf("28.001 has been cut to %d bytes", len(dst))
			}

			if !utf8.ValidString(string(dst)) || !strings.HasPrefix(text, string(dst)) {
				t.Errorf("28.001 has been cut inside of a character: %q", dst)
			}

			if DPT_28001(text).IsValid() || !dst.IsValid() {
				t.Error("28.001: wrong result of IsValid()")
			}
		}
	}

	if data := DPT_28001(strings.Repeat("\x80a", 300)).Pack(); len(data) > 255 {
		t.Errorf("Got %d bytes for invalid UTF-8", len(data))
	}
}

func TestDPT_16_IsValid(t *testing.T) {
	for length, want := range map[int]bool{14: true, 15: false} {
		if got := DPT_16001(strings.Repeat("ü", length)).IsValid(); got != want {
			t.Errorf("16.001 with %d characters: IsValid() = %t", length, got)
		}

		if got := DPT_16000(strings.Repeat("u", length)).IsValid(); got != want {
			t.Errorf("16.000 with %d characters: IsValid() = %t", length, got)
		}
	}
}

func TestStrings(t *testing.T) {
	tests := []struct {
		value fmt.Stringer
		want  string
	}{
		{DPT_3007{C: true, StepCode: 3}, "Increase by 3"},
		{DPT_3007{StepCode: 3}, "Decrease by 3"},
		{DPT_3007{C: true}, "Break"},
		{DPT_3007{}, "Break"},
		{DPT_3008{C: true, StepCode: 1}, "Down by 1"},
		{DPT_3008{StepCode: 1}, "Up by 1"},
		{DPT_3008{C: true}, "Break"},
		{DPT_17001(0), "1"},
		{DPT_17001(63), "64"},
		{DPT_17001(64), "invalid payload"},
		{DPT_131201(1), "1 m³"},
		{DPT_14072(1), "1.00 W m⁻¹ K⁻¹"},
		{DPT_14024(1), "1.00 C"},
		{DPT_14081(1.5), "1.50 VAr"},
		{DPT_141201(1.5), "1.50 l/s"},
		{DPT_9031(0.95), "0.95"},
		{DPT_5100(3), "3 fan stage"},
		// 03_07_02, p. 211
		{DPT_11200(false), "Consumer"},
		{DPT_11200(true), "Producer"},
		{DPT_11201(false), "Positive"},
		{DPT_11201(true), "Negative"},
	}

	for _, test := range tests {
		if got := test.value.String(); got != test.want {
			t.Errorf("%#v: got %q, want %q", test.value, got, test.want)
		}
	}
}

func TestDPT_7_Rounding(t *testing.T) {
	tests := []struct {
		value DatapointValue
		want  uint16
	}{
		{new(DPT_7003(14)), 1}, {new(DPT_7003(19)), 2}, {new(DPT_7003(-10)), 0}, {new(DPT_7003(1e6)), 65535},
		{new(DPT_7004(149)), 1}, {new(DPT_7004(150)), 2}, {new(DPT_7004(-1e9)), 0}, {new(DPT_7004(1e9)), 65535},
	}

	for _, test := range tests {
		if got := test.value.Pack(); !bytes.Equal(got, packU16(test.want)) {
			t.Errorf("%v: got %v, want %v", test.value, got, packU16(test.want))
		}
	}
}

func TestListSupportedTypes(t *testing.T) {
	types := ListSupportedTypes()

	position := -1

	for _, name := range []string{"1.001", "1.1200", "2.001", "9.001", "10.001", "251.600"} {
		next := slices.Index(types, name)
		if next <= position {
			t.Errorf("Wrong position %d of %s", next, name)
		}

		position = next
	}
}

// Except for Unpack, all methods must be available for values, not only for pointers.
func TestMethodSets(t *testing.T) {
	for _, name := range ListSupportedTypes() {
		d, _ := Produce(name)
		value := reflect.TypeOf(d).Elem()

		for method := range reflect.TypeOf(d).Methods() {
			if _, ok := value.MethodByName(method.Name); !ok && method.Name != "Unpack" {
				t.Errorf("%s: %s has a pointer receiver", name, method.Name)
			}
		}
	}
}

func TestDPT_19001_Unpack(t *testing.T) {
	date := func(year, month, day, hour, minute, second int) time.Time {
		return time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
	}

	// 2024-02-29 was a Thursday.
	tests := []struct {
		name string
		data []byte
		date time.Time
		text string
		err  error
	}{
		{"complete", []byte{0, 124, 2, 29, 4<<5 | 12, 30, 15, 0x40, 0}, date(2024, 2, 29, 12, 30, 15),
			"2024/02/29 12:30:15", nil},
		{"holiday", []byte{0, 124, 2, 29, 4<<5 | 12, 30, 15, 0, 0}, date(2024, 2, 29, 12, 30, 15),
			"2024/02/29 12:30:15", nil},
		{"working Sunday", []byte{0, 124, 3, 3, 7<<5 | 12, 30, 15, 0x41, 0xC0}, date(2024, 3, 3, 12, 30, 15),
			"2024/03/03 12:30:15", nil},
		{"time only", []byte{0, 0, 0, 0, 12, 30, 15, 0x3C, 0}, date(0, 1, 1, 12, 30, 15), "12:30:15", nil},
		{"day and time", []byte{0, 0, 0, 0, 7<<5 | 12, 30, 15, 0x38, 0}, date(0, 1, 1, 12, 30, 15),
			"Sunday 12:30:15", nil},
		{"any day and time", []byte{0, 0, 0, 0, 12, 30, 15, 0x38, 0}, date(0, 1, 1, 12, 30, 15), "12:30:15", nil},
		{"no year", []byte{0, 0, 2, 29, 0, 0, 0, 0x34, 0}, date(0, 2, 29, 0, 0, 0), "02/29 00:00:00", nil},
		{"no time", []byte{0, 124, 2, 29, 4 << 5, 0, 0, 0x42, 0}, date(2024, 2, 29, 0, 0, 0), "2024/02/29", nil},
		{"fault", []byte{0, 0, 0, 0, 0, 0, 0, 0x84, 0}, date(1900, 1, 1, 0, 0, 0), "1900/01/01 00:00:00", nil},
		{"end of day", []byte{0, 126, 12, 30, 3<<5 | 24, 0, 0, 0x40, 0x80}, date(2026, 12, 30, 0, 0, 0),
			"2026/12/30 24:00:00", nil},
		{"end of Sunday", []byte{0, 124, 3, 3, 7<<5 | 24, 0, 0, 0, 0}, date(2024, 3, 3, 0, 0, 0),
			"2024/03/03 24:00:00", nil},
		{"end of day, no year", []byte{0, 0, 2, 29, 24, 0, 0, 0x34, 0}, date(0, 2, 29, 0, 0, 0), "02/29 24:00:00", nil},
		{"24:00 only", []byte{0, 0, 0, 0, 24, 0, 0, 0x3C, 0}, date(0, 1, 1, 0, 0, 0), "24:00:00", nil},
		{"no leap year", []byte{0, 123, 2, 29, 0, 0, 0, 0, 0}, time.Time{}, "", ErrOutOfRange},
		{"month 0", []byte{0, 124, 0, 1, 0, 0, 0, 0, 0}, time.Time{}, "", ErrOutOfRange},
		{"hour 25", []byte{0, 124, 1, 1, 25, 0, 0, 0, 0}, time.Time{}, "", ErrOutOfRange},
		{"minute 60", []byte{0, 124, 1, 1, 0, 60, 0, 0, 0}, time.Time{}, "", ErrOutOfRange},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var d DPT_19001

			if err := d.Unpack(test.data); err != test.err {
				t.Fatalf("Got error %v, want %v", err, test.err)
			} else if err != nil {
				return
			}

			if !d.Date.Equal(test.date) || d.String() != test.text {
				t.Errorf("Got %v and %q, want %v and %q", d.Date, d, test.date, test.text)
			}

			// The values of a corrupted message are not kept.
			if d.F {
				return
			}

			// Otherwise, a received value can be sent again without changes.
			packed := d.Pack()
			if !bytes.Equal(packed[4:], test.data[4:]) || (!d.NY && packed[1] != test.data[1]) ||
				(!d.ND && !bytes.Equal(packed[2:4], test.data[2:4])) {
				t.Errorf("Got % x after packing, want % x", packed, test.data)
			}
		})
	}
}

func TestDPT_19001_Pack(t *testing.T) {
	zone := time.FixedZone("test", 0)
	monday := time.Date(2024, 3, 4, 8, 0, 0, 0, zone)
	sunday := time.Date(2024, 3, 3, 8, 0, 0, 0, zone)

	tests := []struct {
		name    string
		value   DPT_19001
		weekday byte
		flags   byte
	}{
		{"Monday", DPT_19001{Date: monday}, 1, 0x40},
		{"Sunday", DPT_19001{Date: sunday}, 7, 0},
		{"public holiday", DPT_19001{Date: monday, Holiday: true}, 1, 0},
		{"working Sunday", DPT_19001{Date: sunday, WD: true}, 7, 0x40},
		{"summer time", DPT_19001{Date: sunday, SUTI: true}, 7, 0x01},
		{"other day", DPT_19001{Date: monday, DayOfWeek: 6}, 6, 0},
		{"end of Monday", DPT_19001{Date: monday, SP24: true}, 1, 0x40},
		{"24:00 only", DPT_19001{SP24: true}, 0, 0x1C},
	}

	for _, test := range tests {
		data := test.value.Pack()
		if data[4]>>5 != test.weekday || data[7] != test.flags {
			t.Errorf("%s: got day %d and flags %#x, want %d and %#x",
				test.name, data[4]>>5, data[7], test.weekday, test.flags)
		}

		var d DPT_19001
		if err := d.Unpack(data); err != nil {
			t.Errorf("%s: unexpected error %v", test.name, err)
		}
	}
}
