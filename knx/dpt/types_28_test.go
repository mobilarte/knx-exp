// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"fmt"
	"strings"
	"testing"
)

// Test DPT 28.001 with some special inputs
func TestDPT_28001(t *testing.T) {
	var dst DPT_28001

	// Test with ASCII string
	src := DPT_28001("KNX is OK")
	buf := src.Pack()

	if fmt.Sprintf("%x", buf) != "004b4e58206973204f4b00" {
		t.Errorf("Error packing [%s] => [%x]", src, buf)
	}

	err := dst.Unpack(buf)
	if err != nil {
		t.Errorf("Error unpacking [%x]", buf)
	}

	// Test with an empty string
	src = DPT_28001("")
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Error unpacking [%x] => [%s]", buf, dst)
	}

	if dst.String() != src.String() {
		t.Errorf("Error comparing [%s]/%d => [%s]/%d", src, len(src), dst, len(dst))
	}

	// Test with a very long string
	src = DPT_28001(strings.Repeat("|01234567890123456789", 12))
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Error unpacking [%x] => [%s]", buf, dst)
	}

	if dst.String() != string(src) {
		t.Errorf("Error comparing [%s]/%d => [%s]/%d", src, len(src), dst, len(dst))
	}

	// Test with Latin1 chars
	src = DPT_28001("Latin1:çäüöàéè")
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Unpacking error [%x] => [%s]", buf, dst)
	}

	if dst.String() != src.String() {
		t.Errorf("Unexpected ISO-8859-1 chars [%s] => [%s]", src, dst)
	}

	// Test with mixed chars, 1, 2 and 3 bytes
	// Length = 17 = 3 * 2 + 5 * 1 + 2 * 3
	src = DPT_28001("çäühello你好")
	buf = src.Pack()

	err = dst.Unpack(buf)
	if err != nil {
		t.Errorf("Error unpacking [%s] => [%s]", src, dst)
	}

	if dst.String() != src.String() {
		t.Errorf("Error when comparing [%s] => [%s]", src, dst)
	}

	if len(dst) != 17 {
		t.Errorf("Lost or gained something [%s] => [%s]", src, dst)
	}
}

func TestDPT_28001UnpackRejectsTruncatedData(t *testing.T) {
	for _, data := range [][]byte{nil, {0}} {
		var value DPT_28001
		if err := value.Unpack(data); err != ErrInvalidLength {
			t.Errorf("Unpack(%v) error = %v, want %v", data, err, ErrInvalidLength)
		}
	}
}

func TestDPT_28001UnpackRequiresTerminator(t *testing.T) {
	value := DPT_28001("unchanged")
	if err := value.Unpack([]byte{0, 'a', 'b'}); err != ErrInvalidData {
		t.Errorf("Got error %v, want %v", err, ErrInvalidData)
	}

	if value != "unchanged" {
		t.Errorf("Value has been changed to %q", value)
	}
}

func TestDPT_28001_InvalidUTF8(t *testing.T) {
	// A single byte of ISO-8859-1, a cut character, an overlong form and a surrogate.
	for _, text := range []string{"Z\xfcrich", "a\xe4\xbd", "\xc0\xaf", "\xed\xa0\x80"} {
		value := DPT_28001("unchanged")

		data := append([]byte{0}, text...)
		if err := value.Unpack(append(data, 0)); err != ErrInvalidData {
			t.Errorf("%q: got error %v, want %v", text, err, ErrInvalidData)
		}

		if value != "unchanged" {
			t.Errorf("%q: value has been changed to %q", text, value)
		}

		// The own messages must always be valid.
		if err := value.Unpack(DPT_28001(text).Pack()); err != nil {
			t.Errorf("%q: got error %v after packing", text, err)
		}
	}

	var dst DPT_28001
	if err := dst.Unpack(DPT_28001("Z\xfcrich").Pack()); err != nil || dst != "Z rich" {
		t.Errorf("Got %q (error %v), want %q", dst, err, "Z rich")
	}
}
