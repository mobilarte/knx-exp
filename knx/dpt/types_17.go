// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"fmt"
)

// DPT_17001 represents DPT 17.001 (G) / DPT_SceneNumber.
// Reference: 03_07_02, 3.18, page 48.
// Valid values are 0 to 63. Higher values are sent as 63.
type DPT_17001 uint8

func (d DPT_17001) Pack() []byte {
	if d.IsValid() {
		return packU8(d)
	} else {
		return packU8(uint8(63))
	}
}

func (d *DPT_17001) Unpack(data []byte) error {
	var value uint8

	if err := unpackU8(data, &value); err != nil {
		return err
	}

	if value&0xC0 != 0 {
		return ErrBadReservedBits
	}

	*d = DPT_17001(value)

	return nil
}

func (d DPT_17001) Unit() string {
	return ""
}

// IsValid is necessary because the scene number has 6 bits.
func (d DPT_17001) IsValid() bool {
	return d <= 0x3F
}

// String returns the scene number as [1..64], like DPT_18001 and ETS.
func (d DPT_17001) String() string {
	if !d.IsValid() {
		return "invalid payload"
	}

	return fmt.Sprintf("%d", uint8(d)+1)
}
