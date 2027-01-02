package dpt

import (
	"fmt"
)

// DPT_251600 represents DPT 251.600 (FB) / DPT_Colour_RGBW.
// Reference: 03_07_02, 6.18, page 194.
// Format U8U8U8U8r8r4B4. The colours are the encoded values, 0 to 255 for 0 to 100 %, like DPT 5.001.
type DPT_251600 struct {
	Red        uint8
	Green      uint8
	Blue       uint8
	White      uint8
	RedValid   bool
	GreenValid bool
	BlueValid  bool
	WhiteValid bool
}

func (d DPT_251600) Pack() []byte {
	validBits := packB4(d.RedValid, d.GreenValid, d.BlueValid, d.WhiteValid)

	return []byte{0, d.Red, d.Green, d.Blue, d.White, uint8(0), validBits}
}

func (d *DPT_251600) Unpack(data []byte) error {
	if len(data) != 7 {
		return ErrInvalidLength
	}

	if data[5] != 0 {
		return ErrBadReservedBits
	}

	var redValid, greenValid, blueValid, whiteValid bool

	err := unpackB4(data[6], &redValid, &greenValid, &blueValid, &whiteValid)
	if err != nil {
		return err
	}

	*d = DPT_251600{
		Red:        uint8(data[1]),
		Green:      uint8(data[2]),
		Blue:       uint8(data[3]),
		White:      uint8(data[4]),
		RedValid:   redValid,
		GreenValid: greenValid,
		BlueValid:  blueValid,
		WhiteValid: whiteValid,
	}

	return nil
}

func (d DPT_251600) Unit() string {
	return ""
}

func (d DPT_251600) String() string {
	var valid uint8
	if d.RedValid {
		valid |= 0x8
	}

	if d.GreenValid {
		valid |= 0x4
	}

	if d.BlueValid {
		valid |= 0x2
	}

	if d.WhiteValid {
		valid |= 0x1
	}

	return fmt.Sprintf("%d %d %d %d | %04b", d.Red, d.Green, d.Blue, d.White, valid)
}
