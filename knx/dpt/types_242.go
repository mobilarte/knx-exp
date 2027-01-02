package dpt

import (
	"fmt"
)

// DPT_242600 represents DPT 242.600 (FB) / DPT_Colour_xyY.
// Reference: 03_07_02, 6.9, page 184.
// Format U16U16U8r6B2. The fields are the encoded values: X and Y are 0 to 65535 for the coordinates 0
// to 1, and YBrightness is 0 to 255 for 0 to 100 %, like DPT 5.001.
type DPT_242600 struct {
	X               uint16
	Y               uint16
	YBrightness     uint8
	ColorValid      bool
	BrightnessValid bool
}

func (d DPT_242600) Pack() []byte {
	validBits := packB2(d.ColorValid, d.BrightnessValid)

	x := packU16(uint16(d.X))
	y := packU16(uint16(d.Y))

	return []byte{0, x[1], x[2], y[1], y[2], d.YBrightness, validBits[0]}
}

func (d *DPT_242600) Unpack(data []byte) error {
	if len(data) != 7 {
		return ErrInvalidLength
	}

	var colorValid, brightnessValid bool

	err := unpackB2([]byte{data[6]}, &colorValid, &brightnessValid)
	if err != nil {
		return err
	}

	var x, y uint16

	xData := []byte{0}
	xData = append(xData, data[1], data[2])

	err = unpackU16(xData, &x)
	if err != nil {
		return ErrInvalidData
	}

	yData := []byte{0}
	yData = append(yData, data[3], data[4])

	err = unpackU16(yData, &y)
	if err != nil {
		return ErrInvalidData
	}

	*d = DPT_242600{
		X:               x,
		Y:               y,
		YBrightness:     uint8(data[5]),
		ColorValid:      colorValid,
		BrightnessValid: brightnessValid,
	}

	return nil
}

func (d DPT_242600) Unit() string {
	return ""
}

func (d DPT_242600) String() string {
	return fmt.Sprintf("x: %d y: %d Y: %d ColorValid: %t, BrightnessValid: %t",
		d.X, d.Y, d.YBrightness, d.ColorValid, d.BrightnessValid)
}
