// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

// DPT_4001 represents DPT 4.001 (G) / DPT_Char_ASCII.
// Reference: 03_07_02, 3.4, page 31.
// A single character, for example DPT_4001('A'). Devices do not have to support control characters.
type DPT_4001 uint8

func (d DPT_4001) Pack() []byte {
	if !d.IsValid() {
		return packU8(uint8(' ')) // like DPT 16.000
	}

	return packU8(d)
}

// Unpack rejects characters that are not ASCII. In DPT 16.000, they are replaced because the rest of the
// text is still useful, but here nothing else is left.
func (d *DPT_4001) Unpack(data []byte) error {
	return unpackB8(data, d, 0x7F)
}

func (d DPT_4001) Unit() string {
	return ""
}

// IsValid is necessary because the highest bit is always 0. Pack sends a space for other characters.
func (d DPT_4001) IsValid() bool {
	return d <= 0x7F
}

func (d DPT_4001) String() string {
	return string(rune(d))
}

// DPT_4002 represents DPT 4.002 (G) / DPT_Char_8859_1.
// Reference: 03_07_02, 3.4, page 31.
// A single character of ISO 8859-1, for example DPT_4002('ü'). Devices do not have to support control
// characters.
type DPT_4002 uint8

func (d DPT_4002) Pack() []byte {
	return packU8(d)
}

func (d *DPT_4002) Unpack(data []byte) error {
	return unpackU8(data, d)
}

func (d DPT_4002) Unit() string {
	return ""
}

// String returns the character. The codes of ISO 8859-1 are the same in Unicode.
func (d DPT_4002) String() string {
	return string(rune(d))
}
