// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"bytes"
	"math"
	"math/rand"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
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
	case 11, 24, 28, 242, 251:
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
	case main == 24 || main == 28:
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
			if main == 242 || main == 251 {
				data[size-1] &= 0xF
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

// normalized returns the message that Pack is expected to send after the given one was received.
// Reserved bits are cleared, and the best resolution is used.
func normalized(name string, main int, data []byte) []byte {
	want := bytes.Clone(data)

	switch main {
	case 1:
		want[0] &= 0x01

	case 3:
		want[0] &= 0x0F

	case 9:
		value := decodeF16(data)
		if raised := raisedF16[name]; value == raised.received {
			value = raised.sent
		}

		exponent := 0
		for value < -2048 || value > 2047 {
			value /= 2 // never leaves a remainder, as the value has been received like this
			exponent++
		}

		want[1] = byte(value>>8)&0x87 | byte(exponent<<3)
		want[2] = byte(value)

	case 10:
		want[2] &= 0x3F
		want[3] &= 0x3F

	case 11:
		if bytes.Equal(data, make([]byte, 4)) {
			copy(want[1:], []byte{1, 1, 90})
		}

	case 16:
		// The text ends at the first zero.
		if end := bytes.IndexByte(want[1:], 0); end >= 0 {
			clear(want[1+end:])
		}

		if name == "16.000" {
			for i := range want {
				want[i] &= 0x7F
			}
		}

	case 251:
		want[5] = 0
	}

	return want
}

// Number of messages that Unpack accepts, if these are not all of them.
var acceptedMessages = map[string]int{
	"8.010": 65535, // 0x7FFF means invalid data
	// Only values of at least -273 °C and -459.6 °F.
	"9.001": 44366, "9.027": 45874,
	"11.001": 36526, // 100 years with 25 leap days, and the message with zeros only
	"17.001": 64, "18.001": 128, "21.001": 32, "21.002": 8,
}

// Types of main type 9 without negative values.
var unsignedF16 = []string{
	"9.004", "9.005", "9.006", "9.007", "9.008", "9.028", "9.029", "9.030", "9.031",
}

// Every message that is accepted must be the same after Unpack and Pack, except for reserved bits.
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

				want := normalized(name, main, data)

				packed := value.Pack()
				if !bytes.Equal(packed, want) {
					t.Fatalf("% x: got % x (%v), want % x", data, packed, value, want)
				}

				// If the message has been changed, it must still have the same meaning.
				if bytes.Equal(packed, data) || (main == 9 && decodeF16(packed) != decodeF16(data)) {
					continue
				}

				// This byte is not ASCII. It becomes a zero, which ends the text when received again.
				if name == "16.000" && bytes.IndexByte(data, 0x80) >= 0 {
					continue
				}

				again, _ := Produce(name)
				if err := again.Unpack(packed); err != nil || !reflect.DeepEqual(again, value) {
					t.Fatalf("% x: got %v (error %v) after sending % x, want %v", data, again, err, packed, value)
				}
			}

			want, limited := acceptedMessages[name]

			switch {
			case limited:
			case main == 10 || main == 242:
				// It depends on the random messages, about 66 % and 25 %.
				if accepted < len(messages)/5 {
					t.Errorf("Only %d of %d messages have been accepted", accepted, len(messages))
				}

				return
			case slices.Contains(unsignedF16, name):
				want = 32767
			case main == 2:
				want = 4 // reserved bits are rejected
			case main == 9:
				want = 65535 // 0x7FFF means invalid data
			case main == 251:
				want = len(messages) - 1 // one of them has reserved bits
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

	switch main {
	case 5, 7, 12, 17, 18, 20, 21:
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
