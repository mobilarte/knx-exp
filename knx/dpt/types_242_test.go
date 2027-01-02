package dpt

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

func TestDPT_242600(t *testing.T) {
	var (
		buf []byte
		dst DPT_242600
	)

	sources := []DPT_242600{
		{X: 0, Y: 0, YBrightness: 1, ColorValid: true, BrightnessValid: true},
		{X: 65535, Y: 1, YBrightness: 255, ColorValid: true, BrightnessValid: true},
		{X: 32767, Y: 32767, YBrightness: 127, ColorValid: true, BrightnessValid: true},
		{X: 6553, Y: 58981, YBrightness: 127, ColorValid: true, BrightnessValid: true},
	}

	for _, src := range sources {
		buf = src.Pack()

		err := dst.Unpack(buf)
		if err != nil {
			t.Error(err)
		}

		if !reflect.DeepEqual(src, dst) {
			fmt.Printf("%+v\n", src)
			fmt.Printf("%+v\n", dst)
			t.Errorf("Value [%s] after pack/unpack for DPT_242600 differs. Original value was [%v]!", dst, src)
		}
	}
}

func TestDPT_242600_ReservedBits(t *testing.T) {
	var dst DPT_242600
	if err := dst.Unpack([]byte{0, 1, 2, 3, 4, 0, 0x07}); !errors.Is(err, ErrBadReservedBits) {
		t.Errorf("Got error %v, want %v", err, ErrBadReservedBits)
	}
}
