// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// DPT_254600 represents DPT 254.600 (FB) / DPT_Relative_Control_RGB.
// Reference: 03_07_02, 6.21, page 197.
// Format r4B1U3r4B1U3r4B1U3. Each colour is encoded like DPT 3.007: C is true to increase it, and
// StepCode 0 stops the change. All colours are always valid. Use DPT 252.600 to change only some of them.
type DPT_254600 struct {
	Red   DPT_3007
	Green DPT_3007
	Blue  DPT_3007
}

func (d DPT_254600) Pack() []byte {
	return packSteps(d.Red, d.Green, d.Blue)
}

func (d *DPT_254600) Unpack(data []byte) error {
	var value DPT_254600

	if err := unpackSteps(data, &value.Red, &value.Green, &value.Blue); err != nil {
		return err
	}

	*d = value

	return nil
}

func (d DPT_254600) Unit() string {
	return ""
}

// IsValid is necessary because each StepCode has 3 bits. Pack does not send the others.
func (d DPT_254600) IsValid() bool {
	return d.Red.IsValid() && d.Green.IsValid() && d.Blue.IsValid()
}

func (d DPT_254600) String() string {
	return fmt.Sprintf("%s | %s | %s", d.Red, d.Green, d.Blue)
}
