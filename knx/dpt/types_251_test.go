// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

func TestDPT_251600(t *testing.T) {
	var (
		buf []byte
		dst DPT_251600
	)

	sources := []DPT_251600{
		{Red: 255, Green: 96, Blue: 0, White: 18, RedValid: true, GreenValid: true, BlueValid: true, WhiteValid: true},
		{Red: 255, Green: 96, Blue: 0, White: 18, RedValid: false, GreenValid: false, BlueValid: false, WhiteValid: false},
		{Red: 255, Green: 96, Blue: 0, White: 18, RedValid: false, GreenValid: true, BlueValid: true, WhiteValid: true},
		{Red: 255, Green: 96, Blue: 0, White: 18, RedValid: true, GreenValid: false, BlueValid: true, WhiteValid: true},
		{Red: 255, Green: 96, Blue: 0, White: 18, RedValid: true, GreenValid: true, BlueValid: false, WhiteValid: true},
		{Red: 255, Green: 96, Blue: 0, White: 18, RedValid: true, GreenValid: true, BlueValid: true, WhiteValid: false},
	}

	for _, src := range sources {
		buf = src.Pack()
		_ = dst.Unpack(buf)

		if !reflect.DeepEqual(src, dst) {
			fmt.Printf("%+v\n", src)
			fmt.Printf("%+v\n", dst)
			t.Errorf("Value [%s] after pack/unpack for DPT_251600 differs. Original value was [%v].", dst, src)
		}
	}
}

func TestDPT_251600_ReservedBits(t *testing.T) {
	var dst DPT_251600
	for _, data := range [][]byte{{0, 1, 2, 3, 4, 0, 0x1F}, {0, 1, 2, 3, 4, 1, 0x0F}} {
		if err := dst.Unpack(data); !errors.Is(err, ErrBadReservedBits) {
			t.Errorf("% x: got error %v, want %v", data, err, ErrBadReservedBits)
		}
	}
}
