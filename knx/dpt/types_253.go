// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// DPT_253600 represents DPT 253.600 (FB) / DPT_Relative_Control_xyY.
// Reference: 03_07_02, 6.20, page 196.
// Format r4B1U3r4B1U3r4B1U3r5B3. Each field is encoded like DPT 3.007, and StepCode 0 stops
// the change. C is true to increase the distance to the white point (Saturation), the wavelength of the
// colour (Colour) or the brightness (Brightness).
type DPT_253600 struct {
	Saturation      DPT_3007
	Colour          DPT_3007
	Brightness      DPT_3007
	SaturationValid bool
	ColourValid     bool
	BrightnessValid bool
}

func (d DPT_253600) Pack() []byte {
	return append(packSteps(d.Saturation, d.Colour, d.Brightness),
		packB4(false, d.SaturationValid, d.ColourValid, d.BrightnessValid))
}

func (d *DPT_253600) Unpack(data []byte) error {
	if len(data) != 5 {
		return ErrInvalidLength
	}

	if data[4]&0xF8 != 0 {
		return ErrBadReservedBits
	}

	var value DPT_253600

	if err := unpackSteps(data[:4], &value.Saturation, &value.Colour, &value.Brightness); err != nil {
		return err
	}

	value.SaturationValid = data[4]&0x4 != 0
	value.ColourValid = data[4]&0x2 != 0
	value.BrightnessValid = data[4]&0x1 != 0

	*d = value

	return nil
}

func (d DPT_253600) Unit() string {
	return ""
}

// IsValid is necessary because each StepCode has 3 bits. Pack does not send the others.
func (d DPT_253600) IsValid() bool {
	return d.Saturation.IsValid() && d.Colour.IsValid() && d.Brightness.IsValid()
}

func (d DPT_253600) String() string {
	return fmt.Sprintf("%s | %s | %s | %03b", d.Saturation, d.Colour, d.Brightness,
		packB4(false, d.SaturationValid, d.ColourValid, d.BrightnessValid))
}
