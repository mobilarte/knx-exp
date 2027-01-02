// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"fmt"
	"math"
)

// DPT_5001 represents DPT 5.001 (G) / DPT_Scaling.
// Reference: 03_07_02, 3.5.1, page 32.
type DPT_5001 float32

func (d DPT_5001) Pack() []byte {
	if d <= 0 {
		return packU8(uint8(0))
	} else if d >= 100 {
		return packU8(uint8(255))
	} else {
		return packU8(uint8(math.Round(float64(d) * 255 / 100)))
	}
}

func (d *DPT_5001) Unpack(data []byte) error {
	var value uint8

	if err := unpackU8(data, &value); err != nil {
		return err
	}

	*d = DPT_5001(value) / 2.55

	return nil
}

func (d DPT_5001) Unit() string {
	return "%"
}

// IsValid is necessary because Pack sends values below 0 % as 0 % and above 100 % as 100 %.
func (d DPT_5001) IsValid() bool {
	return d >= 0 && d <= 100
}

func (d DPT_5001) String() string {
	return fmt.Sprintf("%.2f %%", float32(d))
}

// DPT_5003 represents DPT 5.003 (G) / DPT_Angle.
// Reference: 03_07_02, 3.5.1, page 32.
type DPT_5003 float32

func (d DPT_5003) Pack() []byte {
	if d <= 0 {
		return packU8(uint8(0))
	} else if d >= 360 {
		return packU8(uint8(255))
	} else {
		return packU8(uint8(math.Round(float64(d) * 255 / 360)))
	}
}

func (d *DPT_5003) Unpack(data []byte) error {
	var value uint8

	if err := unpackU8(data, &value); err != nil {
		return err
	}

	*d = DPT_5003(float32(value) * 360 / 255)

	return nil
}

func (d DPT_5003) Unit() string {
	return "°"
}

// IsValid is necessary because Pack sends values below 0 ° as 0 ° and above 360 ° as 360 °.
func (d DPT_5003) IsValid() bool {
	return d >= 0 && d <= 360
}

func (d DPT_5003) String() string {
	return fmt.Sprintf("%.0f°", float32(d))
}

// DPT_5004 represents DPT 5.004 (FB) / DPT_Percent_U8.
// Reference: 03_07_02, 3.5.1, page 32.
type DPT_5004 uint8

func (d DPT_5004) Pack() []byte {
	return packU8(d)
}

func (d *DPT_5004) Unpack(data []byte) error {
	return unpackU8(data, d)
}

func (d DPT_5004) Unit() string {
	return "%"
}

func (d DPT_5004) String() string {
	return fmt.Sprintf("%d %%", d)
}

// DPT_5005 represents DPT 5.005 (G) / DPT_DecimalFactor.
// Reference: 03_07_02, 3.5.1, page 32.
type DPT_5005 uint8

func (d DPT_5005) Pack() []byte {
	return packU8(d)
}

func (d *DPT_5005) Unpack(data []byte) error {
	return unpackU8(data, d)
}

func (d DPT_5005) Unit() string {
	return ""
}

func (d DPT_5005) String() string {
	return fmt.Sprintf("%d", d)
}

// DPT_5006 represents DPT 5.006 (G) / DPT_Tariff.
// Reference: 03_07_02, 3.5.2.2, page 33.
// The value 255 is reserved and shall be ignored on reception, so Unpack returns ErrInvalidData.
type DPT_5006 uint8

func (d DPT_5006) Pack() []byte {
	return packU8(d)
}

func (d *DPT_5006) Unpack(data []byte) error {
	var value DPT_5006
	if err := unpackU8(data, &value); err != nil {
		return err
	}

	if !value.IsValid() {
		return ErrInvalidData
	}

	*d = value

	return nil
}

func (d DPT_5006) Unit() string {
	return ""
}

func (d DPT_5006) String() string {
	if !d.IsValid() {
		return "Reserved"
	}

	return fmt.Sprintf("%d", d)
}

// IsValid is false for 255, which is reserved and shall not be transmitted.
func (d DPT_5006) IsValid() bool {
	return d != 255
}

// DPT_5010 represents DPT 5.010 (G) / DPT_Value_1_Ucount.
// Reference: 03_07_02, 3.5.2.1, page 33.
type DPT_5010 uint8

func (d DPT_5010) Pack() []byte {
	return packU8(d)
}

func (d *DPT_5010) Unpack(data []byte) error {
	return unpackU8(data, d)
}

func (d DPT_5010) Unit() string {
	return "counter pulses"
}

func (d DPT_5010) String() string {
	return fmt.Sprintf("%d counter pulses", d)
}

// DPT_5100 represents DPT 5.100 / DPT_FanStage.
// Reference: KNX master data. It is not part of 03_07_02 v02.02.01.
type DPT_5100 uint8

func (d DPT_5100) Pack() []byte {
	return packU8(d)
}

func (d *DPT_5100) Unpack(data []byte) error {
	return unpackU8(data, d)
}

func (d DPT_5100) Unit() string {
	return "fan stage"
}

func (d DPT_5100) String() string {
	return fmt.Sprintf("%d fan stage", d)
}
