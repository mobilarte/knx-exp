// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// DPT_252600 represents DPT 252.600 (FB) / DPT_Relative_Control_RGBW.
// Reference: 03_07_02, 6.19, page 195.
// Format r4B1U3r4B1U3r4B1U3r4B1U3r4B4. Each colour is encoded like DPT 3.007: C is true to
// increase it, and StepCode 0 stops the change.
type DPT_252600 struct {
	Red        DPT_3007
	Green      DPT_3007
	Blue       DPT_3007
	White      DPT_3007
	RedValid   bool
	GreenValid bool
	BlueValid  bool
	WhiteValid bool
}

func (d DPT_252600) Pack() []byte {
	return append(packSteps(d.Red, d.Green, d.Blue, d.White),
		packB4(d.RedValid, d.GreenValid, d.BlueValid, d.WhiteValid))
}

func (d *DPT_252600) Unpack(data []byte) error {
	if len(data) != 6 {
		return ErrInvalidLength
	}

	if data[5]&0xF0 != 0 {
		return ErrBadReservedBits
	}

	var value DPT_252600

	if err := unpackSteps(data[:5], &value.Red, &value.Green, &value.Blue, &value.White); err != nil {
		return err
	}

	value.RedValid = data[5]&0x8 != 0
	value.GreenValid = data[5]&0x4 != 0
	value.BlueValid = data[5]&0x2 != 0
	value.WhiteValid = data[5]&0x1 != 0

	*d = value

	return nil
}

func (d DPT_252600) Unit() string {
	return ""
}

// IsValid is necessary because each StepCode has 3 bits. Pack does not send the others.
func (d DPT_252600) IsValid() bool {
	return d.Red.IsValid() && d.Green.IsValid() && d.Blue.IsValid() && d.White.IsValid()
}

func (d DPT_252600) String() string {
	return fmt.Sprintf("%s | %s | %s | %s | %04b", d.Red, d.Green, d.Blue, d.White,
		packB4(d.RedValid, d.GreenValid, d.BlueValid, d.WhiteValid))
}
