package dpt

import (
	"fmt"
)

// DPT_232600 represents DPT 232.600 (G) / DPT_Colour_RGB.
// Reference: 03_07_02, 6.6.1, page 182.
// Format U8U8U8. The values are 0 to 255, the standard does not define them as a percentage.
type DPT_232600 struct {
	Red   uint8
	Green uint8
	Blue  uint8
}

func (d DPT_232600) Pack() []byte {
	return pack3U8(d.Red, d.Green, d.Blue)
}

func (d *DPT_232600) Unpack(data []byte) error {
	if len(data) != 4 {
		return ErrInvalidLength
	}

	err := unpack3U8(data, &d.Red, &d.Green, &d.Blue)
	if err != nil {
		return ErrInvalidLength
	}

	return nil
}

func (d DPT_232600) Unit() string {
	return ""
}

func (d DPT_232600) String() string {
	return fmt.Sprintf("%d %d %d", d.Red, d.Green, d.Blue)
}
