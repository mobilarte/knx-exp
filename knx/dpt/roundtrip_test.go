// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// mainType returns the number before the point.
func mainType(t *testing.T, name string) int {
	t.Helper()

	number, _, _ := strings.Cut(name, ".")

	value, err := strconv.Atoi(number)
	if err != nil {
		t.Fatal(err)
	}

	return value
}

var (
	roundTripMu    sync.Mutex
	roundTripCache = make(map[[2]int][][]byte)
)

// roundTripData returns the messages for a type, which must not be changed. If size has at most 3
// bytes, these are all possible ones, otherwise a random selection.
func roundTripData(main, size int) [][]byte {
	switch main {
	case 10, 11, 24, 28, 242, 249, 250, 251, 252, 253, 254:
	default:
		main = 0 // only depends on the size
	}

	roundTripMu.Lock()
	defer roundTripMu.Unlock()

	key := [2]int{main, size}
	if roundTripCache[key] == nil {
		roundTripCache[key] = newRoundTripData(main, size)
	}

	return roundTripCache[key]
}

func newRoundTripData(main, size int) [][]byte {
	const samples = 2000

	random := rand.New(rand.NewSource(1))

	var messages [][]byte

	switch {
	case main == 28:
		// Valid texts of any length with a terminating zero.
		for i := range samples {
			data := []byte{0}
			for len(data) <= i%(maxVarStringLength-utf8.UTFMax+2) {
				// Characters with 1 to 4 bytes. Surrogates are replaced with a valid character.
				data = utf8.AppendRune(data, rune(random.Intn(1<<[]int{7, 11, 16, 20}[random.Intn(4)])))
			}

			messages = append(messages, append(data, 0))
		}

	case main == 24:
		// Texts of any length with a terminating zero.
		for i := range samples {
			data := make([]byte, i%(maxVarStringLength+1)+2)
			random.Read(data[1 : len(data)-1])
			messages = append(messages, data)
		}

	case main == 11:
		// All combinations without the reserved bits.
		for i := range 1 << 16 {
			messages = append(messages, []byte{0, byte(i >> 11), byte(i >> 7 & 0xF), byte(i & 0x7F)})
		}

	case size == 1:
		// The upper bits belong to the APCI.
		for i := range 1 << 6 {
			messages = append(messages, []byte{byte(i)})
		}

	case size == 2:
		for i := range 1 << 8 {
			messages = append(messages, []byte{0, byte(i)})
		}

	case size == 3:
		for i := range 1 << 16 {
			messages = append(messages, []byte{0, byte(i >> 8), byte(i)})
		}

	default:
		limits := [][]byte{make([]byte, size), bytes.Repeat([]byte{0xff}, size), make([]byte, size)}
		limits[1][0] = 0
		limits[2][1] = 0x80
		messages = append(messages, limits...)

		for range samples {
			data := make([]byte, size)
			random.Read(data[1:])

			// Otherwise, most messages of these types are rejected because of the reserved bits.
			for i, mask := range reservedBits[main] {
				data[i] &^= mask
			}

			messages = append(messages, data)
		}
	}

	return messages
}

// Values of DPT 9.x that are slightly below the minimum, in hundredths. They are accepted, but the
// lowest value within the range is sent.
var raisedF16 = map[string]struct{ received, sent int }{
	"9.001": {-27312, -27296},
	"9.027": {-45984, -45952},
}

// decodeF16 returns the value in hundredths.
func decodeF16(data []byte) int {
	mantissa := int(data[1]&0x7)<<8 | int(data[2])
	if data[1]&0x80 != 0 {
		mantissa -= 2048
	}

	return mantissa << (data[1] >> 3 & 0xF)
}

// normalizeF16 changes the two bytes after the first one to the best resolution.
func normalizeF16(name string, data []byte) {
	value := decodeF16(data)
	if raised := raisedF16[name]; value == raised.received {
		value = raised.sent
	}

	exponent := 0
	for value < -2048 || value > 2047 {
		value /= 2 // never leaves a remainder, as the value has been received like this
		exponent++
	}

	data[1] = byte(value>>8)&0x87 | byte(exponent<<3)
	data[2] = byte(value)
}

// normalized returns the message that Pack is expected to send after the given one was received.
// The best resolution is used.
func normalized(name string, main int, data []byte) []byte {
	want := bytes.Clone(data)

	switch main {
	case 9:
		normalizeF16(name, want)

	case 222, 275:
		// The fields are encoded like 9.001 or 9.002.
		field := "9.002"
		if strings.HasSuffix(name, ".100") {
			field = "9.001"
		}

		for i := 1; i < len(want); i += 2 {
			// This denotes an invalid field.
			if want[i] != 0x7F || want[i+1] != 0xFF {
				normalizeF16(field, want[i-1:i+2])
			}
		}

	case 16:
		// The text ends at the first zero.
		if end := bytes.IndexByte(want[1:], 0); end >= 0 {
			clear(want[1+end:])
		}

		if name == "16.000" {
			for i := range want {
				if want[i] > 0x7F {
					want[i] = ' '
				}
			}
		}
	}

	return want
}

// Number of messages that Unpack accepts, if these are not all of them.
var acceptedMessages = map[string]int{
	"5.006": 255,   // 255 is reserved
	"8.010": 65535, // 0x7FFF means invalid data
	// Only values of at least -273 °C and -459.6 °F.
	"9.001": 44366, "9.027": 45874,
	"11.001": 36525, // 100 years with 25 leap days
	"17.001": 64, "18.001": 128, "26.001": 128,
	"4.001": 128,
	"6.020": 32 * 3, // only one of the 3 modes
	// 2 to the power of the number of bits that are not reserved.
	"21.001": 32, "21.002": 8, "21.101": 2, "21.103": 8, "21.104": 8, "21.105": 2, "21.106": 16, "21.107": 32,
	"21.601": 128, "21.1000": 8, "21.1001": 8,
	"22.100": 256, "22.101": 32768, "22.102": 512, "22.103": 512, "22.1000": 16,
}

// Types of main type 9 without negative values.
var unsignedF16 = []string{
	"9.004", "9.005", "9.006", "9.007", "9.008", "9.028", "9.029", "9.030", "9.031",
}

// Reserved bits of each byte, by main type. The upper two bits of the first byte belong to the APCI.
var reservedBits = map[int][]byte{
	1:   {0x3E},
	2:   {0x3C},
	3:   {0x30},
	10:  {0, 0, 0xC0, 0xC0},
	11:  {0, 0xE0, 0xF0, 0x80},
	17:  {0, 0xC0},
	18:  {0, 0x40},
	19:  {0, 0, 0xF0, 0xE0, 0, 0xC0, 0xC0, 0, 0x3F},
	26:  {0, 0x80},
	242: {0, 0, 0, 0, 0, 0, 0xFC},
	249: {0, 0, 0, 0, 0, 0, 0xF8},
	250: {0, 0xF0, 0xF0, 0xFC},
	251: {0, 0, 0, 0, 0, 0xFF, 0xF0},
	252: {0, 0xF0, 0xF0, 0xF0, 0xF0, 0xF0},
	253: {0, 0xF0, 0xF0, 0xF0, 0xF8},
	254: {0, 0xF0, 0xF0, 0xF0},
}

// Reserved bits of the types for which they are not the same within the main type.
var reservedBitsByName = map[string][]byte{
	"4.001":  {0, 0x80},
	"21.001": {0, 0xE0}, "21.002": {0, 0xF8}, "21.101": {0, 0xFE}, "21.103": {0, 0xF8}, "21.104": {0, 0xF8},
	"21.105": {0, 0xFE}, "21.106": {0, 0xF0}, "21.107": {0, 0xE0}, "21.601": {0, 0x80},
	"21.1000": {0, 0xF8}, "21.1001": {0, 0xF8},
	"22.100": {0, 0xFF, 0}, "22.101": {0, 0x80, 0}, "22.102": {0, 0xFE, 0}, "22.103": {0, 0xFE, 0},
	"22.1000": {0, 0xFF, 0xC9},
}

// Each reserved bit must be rejected, also if the other values are not valid, but no other bit.
func TestReservedBits(t *testing.T) {
	for _, name := range ListSupportedTypes() {
		reserved, ok := reservedBitsByName[name]
		if !ok {
			reserved = reservedBits[mainType(t, name)]
		}

		zero, _ := Produce(name)
		size := len(zero.Pack())

		for bit := range size * 8 {
			if size > 1 && bit < 8 || size == 1 && bit < 2 {
				continue // not part of the value
			}

			data := make([]byte, size)
			data[bit/8] = 0x80 >> (bit % 8)
			want := bit/8 < len(reserved) && reserved[bit/8]&data[bit/8] != 0

			value, _ := Produce(name)
			if err := value.Unpack(data); errors.Is(err, ErrBadReservedBits) != want {
				t.Errorf("%s, % x: got error %v, reserved: %v", name, data, err, want)
			}
		}
	}
}

// Every message that is accepted must be the same after Unpack and Pack.
func TestRoundTrip(t *testing.T) {
	for _, name := range ListSupportedTypes() {
		// Pack derives some of the fields. See TestDPT_19001_Unpack.
		if name == "19.001" {
			continue
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			main := mainType(t, name)
			zero, _ := Produce(name)
			messages := roundTripData(main, len(zero.Pack()))
			accepted := 0

			for _, data := range messages {
				value, _ := Produce(name)
				if value.Unpack(data) != nil {
					continue
				}

				accepted++

				// Exceptions are reserved values, and the value of 8.001 that can denote invalid data.
				if v, ok := value.(Validator); ok && !v.IsValid() && main != 20 && name != "8.001" {
					t.Fatalf("% x: %v has been accepted, but is not valid", data, value)
				}

				want := normalized(name, main, data)

				packed := value.Pack()
				if !bytes.Equal(packed, want) {
					t.Fatalf("% x: got % x (%v), want % x", data, packed, value, want)
				}

				// If the message has been changed, it must still have the same meaning.
				if bytes.Equal(packed, data) || (main == 9 && decodeF16(packed) != decodeF16(data)) {
					continue
				}

				// The text is compared as well, because NaN is not equal to itself.
				again, _ := Produce(name)
				if err := again.Unpack(packed); err != nil ||
					(!reflect.DeepEqual(again, value) && fmt.Sprintf("%#v", again) != fmt.Sprintf("%#v", value)) {
					t.Fatalf("% x: got %v (error %v) after sending % x, want %v", data, again, err, packed, value)
				}
			}

			want, limited := acceptedMessages[name]

			switch {
			case limited:
			case main == 10:
				// It depends on the random messages, about 66 %.
				if accepted < len(messages)/2 {
					t.Errorf("Only %d of %d messages have been accepted", accepted, len(messages))
				}

				return
			case name == "222.100" || name == "275.100":
				// Each field is accepted in about 68 % of the messages, like 9.001.
				if accepted < len(messages)/10 {
					t.Errorf("Only %d of %d messages have been accepted", accepted, len(messages))
				}

				return
			case slices.Contains(unsignedF16, name):
				want = 32767
			case main == 1:
				want = 2 // reserved bits are rejected
			case main == 2:
				want = 4
			case main == 3:
				want = 16
			case main == 9:
				want = 65535 // 0x7FFF means invalid data
			case main == 242 || main == 249 || main == 251:
				want = len(messages) - 1 // one of them has reserved bits
			case main == 250 || main >= 252 && main <= 254:
				want = len(messages) - 2
			default:
				want = len(messages)
			}

			if accepted != want {
				t.Errorf("%d of %d messages have been accepted, want %d", accepted, len(messages), want)
			}
		})
	}
}

// Factors between the transmitted number and the value. The others transmit the value itself.
var scales = map[string]float64{
	"5.001": 100.0 / 255, "5.003": 360.0 / 255,
	"7.003": 10, "7.004": 100,
	"8.003": 10, "8.004": 100, "8.010": 0.01,
}

// decodeNumber returns the value of a message according to its main type. It is independent of the
// functions in formats.go.
func decodeNumber(name string, main int, data []byte) (value float64, ok bool) {
	var raw uint64
	for _, b := range data[1:] {
		raw = raw<<8 | uint64(b)
	}

	if name == "6.020" {
		return 0, false // not a number, but a set of bits
	}

	switch main {
	case 4, 5, 7, 12, 17, 18, 20, 21, 22:
		value = float64(raw)
	case 6, 8, 13, 29:
		// Move the sign to the highest bit and back.
		shift := 64 - 8*(len(data)-1)
		value = float64(int64(raw<<shift) >> shift)
	case 9:
		return float64(decodeF16(data)) / 100, true
	case 14:
		return float64(math.Float32frombits(uint32(raw))), true
	default:
		return 0, false
	}

	if scale, ok := scales[name]; ok {
		value *= scale
	}

	return value, true
}

// A round trip does not notice if Pack and Unpack are wrong in the same way, such as by a factor of
// 1000. This compares the values of all types that contain a single number.
func TestNumbers(t *testing.T) {
	numbers := 0

	for _, name := range ListSupportedTypes() {
		main := mainType(t, name)
		zero, _ := Produce(name)

		if _, ok := decodeNumber(name, main, make([]byte, 9)); !ok {
			// All other types must not be numbers.
			switch kind := reflect.TypeOf(zero).Elem().Kind(); kind {
			case reflect.Bool, reflect.String, reflect.Struct:
			default:
				t.Errorf("%s: %v is not compared", name, kind)
			}

			continue
		}

		numbers++

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for _, data := range roundTripData(main, len(zero.Pack())) {
				checkNumber(t, name, main, data)
			}
		})
	}

	if numbers < 150 {
		t.Errorf("Only %d types have been compared", numbers)
	}
}

// checkNumber compares the received value with decodeNumber.
func checkNumber(t *testing.T, name string, main int, data []byte) {
	dpt, _ := Produce(name)
	if dpt.Unpack(data) != nil {
		return
	}

	if raised, ok := raisedF16[name]; ok && decodeF16(data) == raised.received {
		return
	}

	var got float64

	value := reflect.ValueOf(dpt).Elem()

	switch {
	case value.CanInt():
		got = float64(value.Int())
	case value.CanUint():
		got = float64(value.Uint())
	default:
		got = value.Float()
	}

	want, _ := decodeNumber(name, main, data)

	// The values may be stored with single precision.
	if got == want || math.Abs(got-want) <= 1e-6*math.Abs(want) || (math.IsNaN(got) && math.IsNaN(want)) {
		return
	}

	t.Fatalf("% x: got %v, want %v", data, got, want)
}
