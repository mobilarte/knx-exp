// Copyright 2017 Ole Krüger.
// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"encoding/binary"
	"math"
)

func packB1[T ~bool](b T) []byte {
	if b {
		return []byte{1}
	}

	return []byte{0}
}

func unpackB1[T ~bool](data []byte, b *T) error {
	if len(data) != 1 {
		return ErrInvalidLength
	}

	// The bits before the value shall be 0, see 03_07_02, 1.3.1, page 14.
	if data[0] > 0x1 {
		return ErrBadReservedBits
	}

	*b = data[0] == 0x1

	return nil
}

func packB1U3(c bool, v uint8) []byte {
	if c {
		return []byte{v&0x7 | 0x8}
	}

	return []byte{v & 0x7}
}

func unpackB1U3(data []byte, c *bool, v *uint8) error {
	if len(data) != 1 {
		return ErrInvalidLength
	}

	if data[0] > 0xF {
		return ErrBadReservedBits
	}

	*c = data[0]&0x8 == 0x8
	*v = data[0] & 0x7

	return nil
}

func packB2[T ~bool](b1 T, b0 T) []byte {
	var b byte

	if b1 {
		b |= 0x2
	}

	if b0 {
		b |= 0x1
	}

	return []byte{b}
}

func unpackB2[T ~bool](data []byte, b1 *T, b0 *T) error {
	if len(data) != 1 {
		return ErrInvalidLength
	}

	if data[0] > 0x3 {
		return ErrBadReservedBits
	}

	*b1 = data[0]&0x2 == 0x2
	*b0 = data[0]&0x1 == 0x1

	return nil
}

func packB4[T ~bool](b3 T, b2 T, b1 T, b0 T) byte {
	var b byte

	if b3 {
		b |= 0x8
	}

	if b2 {
		b |= 0x4
	}

	if b1 {
		b |= 0x2
	}

	if b0 {
		b |= 0x1
	}

	return byte(b)
}

func unpackB4[T ~bool](data byte, b3 *T, b2 *T, b1 *T, b0 *T) error {
	if uint8(data) > 15 {
		return ErrBadReservedBits
	}

	*b3 = data&0x8 == 0x8
	*b2 = data&0x4 == 0x4
	*b1 = data&0x2 == 0x2
	*b0 = data&0x1 == 0x1

	return nil
}

func packU8[T ~uint8](i T) []byte {
	return []byte{0, uint8(i)}
}

func unpackU8[T ~uint8](data []byte, i *T) error {
	if len(data) != 2 {
		return ErrInvalidLength
	}

	*i = T(data[1])

	return nil
}

// unpackB8 reads a set of 8 bits. Bits that are not part of the mask are reserved.
func unpackB8[T ~uint8](data []byte, b *T, mask T) error {
	var value T

	if err := unpackU8(data, &value); err != nil {
		return err
	}

	if value&^mask != 0 {
		return ErrBadReservedBits
	}

	*b = value

	return nil
}

func pack3U8[T ~uint8](u2 T, u1 T, u0 T) []byte {
	return []byte{0, uint8(u2), uint8(u1), uint8(u0)}
}

func unpack3U8[T ~uint8](data []byte, u2 *T, u1 *T, u0 *T) error {
	if len(data) != 4 {
		return ErrInvalidLength
	}

	*u2 = T(data[1])
	*u1 = T(data[2])
	*u0 = T(data[3])

	return nil
}

func packV8[T ~int8](i T) []byte {
	return []byte{0, byte(i)}
}

func unpackV8[T ~int8](data []byte, i *T) error {
	if len(data) != 2 {
		return ErrInvalidLength
	}

	*i = T(data[1])

	return nil
}

func packU16[T ~uint16](i T) []byte {
	buffer := make([]byte, 3)

	binary.BigEndian.PutUint16(buffer[1:], uint16(i))

	return buffer
}

func unpackU16[T ~uint16](data []byte, i *T) error {
	if len(data) != 3 {
		return ErrInvalidLength
	}

	*i = T(binary.BigEndian.Uint16(data[1:]))

	return nil
}

// unpackB16 reads a set of 16 bits. Bits that are not part of the mask are reserved.
func unpackB16[T ~uint16](data []byte, b *T, mask T) error {
	var value T

	if err := unpackU16(data, &value); err != nil {
		return err
	}

	if value&^mask != 0 {
		return ErrBadReservedBits
	}

	*b = value

	return nil
}

func packV16[T ~int16](i T) []byte {
	buffer := make([]byte, 3)

	binary.BigEndian.PutUint16(buffer[1:], uint16(i))

	return buffer
}

func unpackV16[T ~int16](data []byte, i *T) error {
	if len(data) != 3 {
		return ErrInvalidLength
	}

	*i = T(int16(binary.BigEndian.Uint16(data[1:])))

	return nil
}

// roundU16 returns the closest value in the range of U16. NaN results in 0.
func roundU16(f float64) uint16 {
	if math.IsNaN(f) {
		return 0
	}

	return uint16(min(max(math.Round(f), 0), math.MaxUint16))
}

// roundV16 returns the closest value in the range of V16. NaN results in 0.
func roundV16(f float64) int16 {
	if math.IsNaN(f) {
		return 0
	}

	return int16(min(max(math.Round(f), math.MinInt16), math.MaxInt16))
}

func packU32[T ~uint32](i T) []byte {
	buffer := make([]byte, 5)

	binary.BigEndian.PutUint32(buffer[1:], uint32(i))

	return buffer
}

func unpackU32[T ~uint32](data []byte, i *T) error {
	if len(data) != 5 {
		return ErrInvalidLength
	}

	*i = T(binary.BigEndian.Uint32(data[1:]))

	return nil
}

func packV32[T ~int32](i T) []byte {
	buffer := make([]byte, 5)

	binary.BigEndian.PutUint32(buffer[1:], uint32(i))

	return buffer
}

func unpackV32[T ~int32](data []byte, i *T) error {
	if len(data) != 5 {
		return ErrInvalidLength
	}

	*i = T(binary.BigEndian.Uint32(data[1:]))

	return nil
}

func packV64[T ~int64](i T) []byte {
	buffer := make([]byte, 9)

	binary.BigEndian.PutUint64(buffer[1:], uint64(i))

	return buffer
}

func unpackV64[T ~int64](data []byte, i *T) error {
	if len(data) != 9 {
		return ErrInvalidLength
	}

	*i = T(binary.BigEndian.Uint64(data[1:]))

	return nil
}

// packF16 encodes the value as 0.01 * M * 2^E, where M is an 11-bit two's complement mantissa with
// its sign in the topmost bit of the first byte, and E a 4-bit exponent. The result is the closest
// value that can be represented. NaN is encoded as 0x7FFF, which denotes invalid data.
func packF16[T ~float64](f T) []byte {
	value := float64(f)

	if math.IsNaN(value) {
		return []byte{0, 0x7F, 0xFF}
	}

	// The upper limit makes sure that 0x7FFF is never the result of a valid number.
	value = min(max(value, -671088.64), 670433.28) * 100

	// Rounding before the range check is important, because it may increase the magnitude.
	exp := 0
	mantissa := math.Round(value)

	for mantissa > 2047 || mantissa < -2048 {
		exp++
		mantissa = math.Round(math.Ldexp(value, -exp))
	}

	m := uint16(int16(mantissa))

	return []byte{0, uint8(m>>8)&0x80 | uint8(exp)<<3 | uint8(m>>8)&0x7, uint8(m)}
}

// isValidF16 checks if the value is at least lowest, and at most the upper limit of all types 9.xxx. It is
// necessary because Pack sends values outside of this range as the closest limit, and NaN as invalid data.
//
// For DPT 9.029 and 9.030, 03_07_02 gives 670760 as the upper limit. This cannot be sent: it would be
// 7FFFh, which denotes invalid data for all types 9.xxx. The KNX master data has the limit used here.
func isValidF16[T ~float64](f T, lowest float64) bool {
	return float64(f) >= lowest && float64(f) <= 670433.28
}

func unpackF16[T ~float64](data []byte, f *T) error {
	if len(data) != 3 {
		return ErrInvalidLength
	}

	// Only this value denotes invalid data. 0xFFFF is a regular value (-327.68).
	if data[1] == 0x7F && data[2] == 0xFF {
		return ErrInvalidData
	}

	m := int(data[1]&0x7)<<8 | int(data[2])

	e := (data[1] >> 3) & 0x0F
	if data[1]&0x80 == 0x80 {
		m -= 2048
	}

	*f = T(m<<e) / 100.0

	return nil
}

func packF32[T ~float32](f T) []byte {
	buffer := make([]byte, 5)

	binary.BigEndian.PutUint32(buffer[1:], math.Float32bits(float32(f)))

	return buffer
}

func unpackF32[T ~float32](data []byte, f *T) error {
	if len(data) != 5 {
		return ErrInvalidLength
	}

	*f = T(math.Float32frombits(binary.BigEndian.Uint32(data[1:])))

	return nil
}
