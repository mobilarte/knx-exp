// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// packSteps encodes each field like DPT 3.007, but in an octet of its own.
func packSteps(steps ...DPT_3007) []byte {
	data := []byte{0}

	for _, step := range steps {
		data = append(data, step.Pack()...)
	}

	return data
}

// unpackSteps decodes the fields written by packSteps. It rejects the reserved bits.
func unpackSteps(data []byte, steps ...*DPT_3007) error {
	if len(data) != 1+len(steps) {
		return ErrInvalidLength
	}

	for i, step := range steps {
		if err := step.Unpack(data[1+i : 2+i]); err != nil {
			return err
		}
	}

	return nil
}

// DPT_250600 represents DPT 250.600 (FB) / DPT_Brightness_Colour_Temperature_Control.
// Reference: 03_07_02, 6.17, page 193.
// Format r4B1U3r4B1U3r6B2. Each field is encoded like DPT 3.007: C is true to increase the value,
// and StepCode 0 stops the change.
type DPT_250600 struct {
	ColourTemperature      DPT_3007
	Brightness             DPT_3007
	ColourTemperatureValid bool
	BrightnessValid        bool
}

func (d DPT_250600) Pack() []byte {
	return append(packSteps(d.ColourTemperature, d.Brightness),
		packB4(false, false, d.ColourTemperatureValid, d.BrightnessValid))
}

func (d *DPT_250600) Unpack(data []byte) error {
	if len(data) != 4 {
		return ErrInvalidLength
	}

	if data[3]&0xFC != 0 {
		return ErrBadReservedBits
	}

	var value DPT_250600

	if err := unpackSteps(data[:3], &value.ColourTemperature, &value.Brightness); err != nil {
		return err
	}

	value.ColourTemperatureValid = data[3]&0x2 != 0
	value.BrightnessValid = data[3]&0x1 != 0

	*d = value

	return nil
}

func (d DPT_250600) Unit() string {
	return ""
}

// IsValid is necessary because each StepCode has 3 bits. Pack does not send the others.
func (d DPT_250600) IsValid() bool {
	return d.ColourTemperature.IsValid() && d.Brightness.IsValid()
}

func (d DPT_250600) String() string {
	return fmt.Sprintf("%s | %s | %02b", d.ColourTemperature, d.Brightness,
		packB4(false, false, d.ColourTemperatureValid, d.BrightnessValid))
}
