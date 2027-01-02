// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"unicode"
	"unicode/utf8"
)

// Maximum number of bytes of a string with variable length. The application data of a frame is limited
// to 255 bytes, including the first byte, which is shared with the APCI, and the terminating zero.
const maxVarStringLength = 253

// DPT_24001 represents DPT 24.001 (G) / DPT_VarString_8859_1.
// Reference: 03_07_02, 3.24, page 60.
// Non-ISO-8859-1 chars will be replaced with a space = 0x20.
// A string longer than 253 chars will be silently truncated.
type DPT_24001 string

func (d DPT_24001) Pack() []byte {
	r := []rune(d)
	length := min(len(r), maxVarStringLength)

	var buffer = make([]byte, length+2)

	for i := range length {
		if r[i] > unicode.MaxLatin1 {
			buffer[i+1] = 0x20
		} else {
			buffer[i+1] = byte(r[i])
		}
	}

	buffer[length+1] = 0x0

	return buffer
}

func (d *DPT_24001) Unpack(data []byte) error {
	if len(data) < 2 {
		return ErrInvalidLength
	}

	// The string must be terminated by a NULL character.
	if data[len(data)-1] != 0x00 {
		return ErrInvalidData
	}

	buffer := make([]rune, len(data[1:len(data)-1]))

	for i, c := range data[1 : len(data)-1] {
		buffer[i] = rune(c)
	}

	*d = DPT_24001(buffer)

	return nil
}

func (d DPT_24001) Unit() string {
	return ""
}

// IsValid is necessary because Pack replaces characters that are not ISO-8859-1, and cuts the text if it
// does not fit into a frame.
func (d DPT_24001) IsValid() bool {
	for _, c := range d {
		if c > unicode.MaxLatin1 {
			return false
		}
	}

	return utf8.RuneCountInString(string(d)) <= maxVarStringLength
}

func (d DPT_24001) String() string {
	return string(d)
}
