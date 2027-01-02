// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"encoding/binary"
	"fmt"
)

// DPT_27001 represents DPT 27.001 (G) / DPT_CombinedInfoOnOff.
// Reference: 03_07_02, 3.26.1, page 62.
// Format B32. It is only permitted for status outputs.
//
// Bit n belongs to output n+1. In On, it is set if the output is on. In Valid, it is set if the output is
// used and its state is valid. Ignore the bits in On that are not set in Valid.
type DPT_27001 struct {
	On    uint16
	Valid uint16
}

func (d DPT_27001) Pack() []byte {
	return packU32(uint32(d.Valid)<<16 | uint32(d.On))
}

func (d *DPT_27001) Unpack(data []byte) error {
	if len(data) != 5 {
		return ErrInvalidLength
	}

	*d = DPT_27001{
		On:    binary.BigEndian.Uint16(data[3:]),
		Valid: binary.BigEndian.Uint16(data[1:]),
	}

	return nil
}

func (d DPT_27001) Unit() string {
	return ""
}

// String returns the bits from output 16 to output 1.
func (d DPT_27001) String() string {
	return fmt.Sprintf("%016b | %016b", d.On, d.Valid)
}
