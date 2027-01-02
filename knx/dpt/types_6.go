// Copyright 2024 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"fmt"
)

// DPT_6001 represents DPT 6.001 (G) / DPT_Percent_V8.
// Reference: 03_07_02, 3.6.1, page 34.
type DPT_6001 int8

func (d DPT_6001) Pack() []byte {
	return packV8(d)
}

func (d *DPT_6001) Unpack(data []byte) error {
	if err := unpackV8(data, d); err != nil {
		return err
	}

	return nil
}

func (d DPT_6001) Unit() string {
	return "%"
}

func (d DPT_6001) String() string {
	return fmt.Sprintf("%d %%", int8(d))
}

// DPT_6010 represents DPT 6.010 (G) / DPT_Value_1_Count.
// Reference: 03_07_02, 3.6.1, page 34.
type DPT_6010 int8

func (d DPT_6010) Pack() []byte {
	return packV8(d)
}

func (d *DPT_6010) Unpack(data []byte) error {
	if err := unpackV8(data, d); err != nil {
		return err
	}

	return nil
}

func (d DPT_6010) Unit() string {
	return "counter pulses"
}

func (d DPT_6010) String() string {
	return fmt.Sprintf("%d counter pulses", int8(d))
}

// DPT_6020 represents DPT 6.020 (FB) / DPT_Status_Mode3.
// Reference: 03_07_02, 3.7, page 34.
// Format B5N3. Mode is the active mode, 0 to 2.
//
// StatusA to StatusE are the transmitted bits, without an interpretation: in the standard, 0 means set and
// 1 means clear, but in the KNX master data it is the other way round. Check what the device uses.
type DPT_6020 struct {
	StatusA bool
	StatusB bool
	StatusC bool
	StatusD bool
	StatusE bool
	Mode    uint8
}

func (d DPT_6020) Pack() []byte {
	status := packB4(d.StatusA, d.StatusB, d.StatusC, d.StatusD)<<1 | packB1(d.StatusE)[0]

	// Each mode has its own bit.
	return []byte{0, status<<3 | 1<<min(d.Mode, 2)}
}

func (d *DPT_6020) Unpack(data []byte) error {
	var value, mode uint8

	if err := unpackU8(data, &value); err != nil {
		return err
	}

	switch value & 0x7 {
	case 0x1:
		mode = 0
	case 0x2:
		mode = 1
	case 0x4:
		mode = 2
	default:
		return ErrOutOfRange // exactly one mode is active
	}

	*d = DPT_6020{
		StatusA: value&0x80 != 0,
		StatusB: value&0x40 != 0,
		StatusC: value&0x20 != 0,
		StatusD: value&0x10 != 0,
		StatusE: value&0x08 != 0,
		Mode:    mode,
	}

	return nil
}

func (d DPT_6020) Unit() string {
	return ""
}

// IsValid is necessary because there are only 3 modes. Pack sends a higher Mode as 2.
func (d DPT_6020) IsValid() bool {
	return d.Mode <= 2
}

// String returns the bits from StatusA to StatusE and the mode.
func (d DPT_6020) String() string {
	status := packB4(d.StatusA, d.StatusB, d.StatusC, d.StatusD)<<1 | packB1(d.StatusE)[0]

	return fmt.Sprintf("%05b mode %d", status, d.Mode)
}
