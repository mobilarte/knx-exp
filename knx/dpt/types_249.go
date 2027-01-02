// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"encoding/binary"
	"fmt"
)

// DPT_249600 represents DPT 249.600 (FB) / DPT_Brightness_Colour_Temperature_Transition.
// Reference: 03_07_02, 6.16, page 192.
// Format U16U16U8r5B3. The heading of the format says 4 octets, but there are 6.
//
// TransitionTime is in milliseconds with a resolution of 100 ms, like DPT 7.004. ColourTemperature is in
// kelvin. Brightness is the encoded value, 0 to 255 for 0 to 100 %, like DPT 5.001.
type DPT_249600 struct {
	TransitionTime         DPT_7004
	ColourTemperature      uint16
	Brightness             uint8
	TransitionTimeValid    bool
	ColourTemperatureValid bool
	BrightnessValid        bool
}

func (d DPT_249600) Pack() []byte {
	data := append(d.TransitionTime.Pack(), packU16(d.ColourTemperature)[1:]...)

	return append(data, d.Brightness,
		packB4(false, d.TransitionTimeValid, d.ColourTemperatureValid, d.BrightnessValid))
}

func (d *DPT_249600) Unpack(data []byte) error {
	if len(data) != 7 {
		return ErrInvalidLength
	}

	if data[6]&0xF8 != 0 {
		return ErrBadReservedBits
	}

	var time DPT_7004
	if err := time.Unpack(data[:3]); err != nil {
		return err
	}

	*d = DPT_249600{
		TransitionTime:         time,
		ColourTemperature:      binary.BigEndian.Uint16(data[3:]),
		Brightness:             data[5],
		TransitionTimeValid:    data[6]&0x4 != 0,
		ColourTemperatureValid: data[6]&0x2 != 0,
		BrightnessValid:        data[6]&0x1 != 0,
	}

	return nil
}

func (d DPT_249600) Unit() string {
	return ""
}

// IsValid is necessary because TransitionTime is limited, see DPT_7004.
func (d DPT_249600) IsValid() bool {
	return d.TransitionTime.IsValid()
}

func (d DPT_249600) String() string {
	return fmt.Sprintf("%s %d K %d | %03b", d.TransitionTime, d.ColourTemperature, d.Brightness,
		packB4(false, d.TransitionTimeValid, d.ColourTemperatureValid, d.BrightnessValid))
}
