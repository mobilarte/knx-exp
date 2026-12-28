// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

// DPT_28001 represents DPT 28.001 (G) / DPT_UTF-8.
// String longer than 254 chars will be truncated.
type DPT_28001 string

func (d DPT_28001) Pack() []byte {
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

	*d = DPT_28001(buf)

	return nil
}

func (d DPT_28001) Unit() string {
	return ""
}

func (d DPT_28001) String() string {
	return string(d)
}
