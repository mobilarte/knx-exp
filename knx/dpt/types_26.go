// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// DPT_26001 represents DPT 26.001 (G) / DPT_SceneInfo.
// Reference: 03_07_02, 3.25, page 61.
// Format r1B1U6. SceneNumber is 0 to 63, as in DPT 17.001 and 18.001.
//
// The transmitted bit is 0 if the scene is active, and 1 if it is inactive. Active is true for an active
// scene, so it is the opposite of this bit.
type DPT_26001 struct {
	Active      bool
	SceneNumber uint8
}

func (d DPT_26001) Pack() []byte {
	value := min(d.SceneNumber, 0x3F)
	if !d.Active {
		value |= 0x40
	}

	return packU8(value)
}

func (d *DPT_26001) Unpack(data []byte) error {
	var value uint8

	if err := unpackB8(data, &value, 0x7F); err != nil {
		return err
	}

	*d = DPT_26001{
		Active:      value&0x40 == 0,
		SceneNumber: value & 0x3F,
	}

	return nil
}

func (d DPT_26001) Unit() string {
	return ""
}

// IsValid is necessary because the scene number has 6 bits. Pack sends higher numbers as 63.
func (d DPT_26001) IsValid() bool {
	return d.SceneNumber <= 0x3F
}

// String returns the scene number as [1..64], like DPT_17001, DPT_18001 and ETS.
func (d DPT_26001) String() string {
	if !d.IsValid() {
		return "invalid payload"
	}

	if d.Active {
		return fmt.Sprintf("active %d", d.SceneNumber+1)
	}

	return fmt.Sprintf("inactive %d", d.SceneNumber+1)
}
