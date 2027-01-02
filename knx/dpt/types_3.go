// Copyright 2024 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// DPT_3007 represents DPT 3.007 (FB) / DPT_Control_Dimming.
// Reference: 03_07_02, 3.3.1, page 29.
// C is true to increase the brightness. StepCode 0 stops the movement.
type DPT_3007 struct {
	C        bool
	StepCode uint8
}

func (d DPT_3007) Pack() []byte {
	return packB1U3(d.C, d.StepCode)
}

func (d *DPT_3007) Unpack(data []byte) error {
	var (
		inc bool
		val uint8
	)

	if err := unpackB1U3(data, &inc, &val); err != nil {
		return err
	}

	*d = DPT_3007{
		C:        inc,
		StepCode: val,
	}

	return nil
}

func (d DPT_3007) Unit() string {
	return ""
}

// IsValid is necessary because StepCode has 3 bits. Pack does not send the others.
func (d DPT_3007) IsValid() bool {
	return d.StepCode < 8
}

func (d DPT_3007) String() string {
	if d.StepCode == 0 {
		return "Break"
	}

	if d.C {
		return fmt.Sprintf("Increase by %d", d.StepCode)
	}

	return fmt.Sprintf("Decrease by %d", d.StepCode)
}

// DPT_3008 represents DPT 3.008 (FB) / DPT_Control_Blinds.
// Reference: 03_07_02, 3.3.2, page 30.
// C is true to move down. StepCode 0 stops the movement.
type DPT_3008 struct {
	C        bool
	StepCode uint8
}

func (d DPT_3008) Pack() []byte {
	return packB1U3(d.C, d.StepCode)
}

func (d *DPT_3008) Unpack(data []byte) error {
	var (
		inc bool
		val uint8
	)

	if err := unpackB1U3(data, &inc, &val); err != nil {
		return err
	}

	*d = DPT_3008{
		C:        inc,
		StepCode: val,
	}

	return nil
}

func (d DPT_3008) Unit() string {
	return ""
}

// IsValid is necessary because StepCode has 3 bits. Pack does not send the others.
func (d DPT_3008) IsValid() bool {
	return d.StepCode < 8
}

func (d DPT_3008) String() string {
	if d.StepCode == 0 {
		return "Break"
	}

	if d.C {
		return fmt.Sprintf("Down by %d", d.StepCode)
	}

	return fmt.Sprintf("Up by %d", d.StepCode)
}
