// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"strings"
	"unicode/utf8"
)

// DPT_28001 represents DPT 28.001 (G) / DPT_UTF-8.
// Reference: 03_07_02, 3.27.1, page 66.
// Invalid UTF-8 is replaced with a space = 0x20 when sending, and rejected with ErrInvalidData when
// receiving.
// A string longer than 253 bytes will be silently truncated, but not inside of a character.
type DPT_28001 string

func (d DPT_28001) Pack() []byte {
	d = DPT_28001(strings.ToValidUTF8(string(d), " "))

	if len(d) > maxVarStringLength {
		end := maxVarStringLength

		// Go back to the start of the character.
		for !utf8.RuneStart(d[end]) {
			end--
		}

		d = d[:end]
	}

	// len(d) gives us the number of bytes in d
	var buf = make([]byte, 1, len(d)+2)

	buf = append(buf, d...)
	buf = append(buf, 0x00)

	return buf
}

func (d *DPT_28001) Unpack(data []byte) error {
	if len(data) < 2 {
		return ErrInvalidLength
	}

	// The string must be terminated by a NULL character.
	if data[len(data)-1] != 0x00 {
		return ErrInvalidData
	}

	var buf = data[1 : len(data)-1]

	if !utf8.Valid(buf) {
		return ErrInvalidData
	}

	*d = DPT_28001(buf)

	return nil
}

func (d DPT_28001) Unit() string {
	return ""
}

// IsValid is necessary because Pack replaces invalid UTF-8, and cuts the text if it does not fit into a
// frame.
func (d DPT_28001) IsValid() bool {
	return len(d) <= maxVarStringLength && utf8.ValidString(string(d))
}

func (d DPT_28001) String() string {
	return string(d)
}
