// Licensed under the MIT license which can be found in the LICENSE file.

package datasecure

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
)

func unhex(t *testing.T, text string) []byte {
	t.Helper()

	data, err := hex.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func testCipher(t *testing.T) *Cipher {
	t.Helper()

	c, err := NewCipher(unhex(t, "000102030405060708090a0b0c0d0e0f"))
	if err != nil {
		t.Fatal(err)
	}

	return c
}

// 03_03_07 Application Layer v02.01.01 AS.pdf
// C.1.1 and C.1.2 S-A_Data-PDU
func TestCipher_Specification(t *testing.T) {
	c := testCipher(t)

	for _, test := range []struct {
		header       Header
		sequence     uint64
		data, secure string
	}{
		{Header{Source: 0xff67, Destination: 0xff00}, 4,
			"03d705351001202122232425262728292a2b2c2d2e2f",
			"900000000000046767242a2308ca76a11774214ee4cf5d94909f743d050d8fc168"},
		{Header{Source: 0xff00, Destination: 0xff67}, 3,
			"03d605351001202122232425262728292a2b2c2d2e2f",
			"90000000000003706f533105503557cb2b24f1dd341b60b7e017ecd6b06849a72b"},
	} {
		secure, err := c.Seal(test.header, 0x90, test.sequence, unhex(t, test.data))
		if err != nil || hex.EncodeToString(secure) != test.secure {
			t.Errorf("got %x, %v, want %s", secure, err, test.secure)
		}

		data, err := c.Open(test.header, unhex(t, test.secure))
		if err != nil || hex.EncodeToString(data) != test.data {
			t.Errorf("got %x, %v, want %s", data, err, test.data)
		}
	}
}

// The specification has no example for this type. The values are calculated with OpenSSL: AES-128-CBC of
// the blocks in figure 100 and annex A, without encrypting the result.
func TestCipher_AuthenticationOnly(t *testing.T) {
	header := Header{Source: 0x2001, Destination: 1, AddressType: 0x80}

	secure, err := testCipher(t).Seal(header, ControlAuthenticated, 5, []byte{0x00, 0x81})
	if want := "000000000000050081" + authenticationOnlyMAC; err != nil || hex.EncodeToString(secure) != want {
		t.Errorf("got %x, %v, want %s", secure, err, want)
	}
}

const authenticationOnlyMAC = "c641cbd2"

func TestCipher_Modified(t *testing.T) {
	c := testCipher(t)
	header := Header{Source: 0x2001, Destination: 1, AddressType: 0x80}

	for _, control := range []uint8{ControlAuthenticated, ControlEncrypted} {
		for _, size := range []int{0, 2, 8, 9, 10, 255} {
			original := bytes.Repeat([]byte{0x5a}, size)

			secure, err := c.Seal(header, control, 42, original)
			if err != nil || len(secure) != size+Overhead {
				t.Fatalf("got %d bytes, %v", len(secure), err)
			}

			if data, err := c.Open(header, secure); err != nil || !bytes.Equal(data, original) {
				t.Fatalf("control %#x, %d bytes: got %x, %v", control, size, data, err)
			}

			for bit := range len(secure) * 8 {
				modified := bytes.Clone(secure)
				modified[bit/8] ^= 1 << (bit % 8)

				if data, err := c.Open(header, modified); err == nil || data != nil {
					t.Fatalf("control %#x, %d bytes: change of bit %d not noticed", control, size, bit)
				}
			}

			for _, other := range []Header{
				{0x2002, 1, 0x80, 0}, {0x2001, 2, 0x80, 0}, {0x2001, 1, 0, 0}, {0x2001, 1, 0x80, 4},
			} {
				if _, err := c.Open(other, secure); !errors.Is(err, ErrAuthentication) {
					t.Errorf("header %v: got error %v", other, err)
				}
			}
		}
	}
}

func TestParse(t *testing.T) {
	secure := unhex(t, "10010203040506"+"0081"+"00000000")
	if sequence, err := Parse(secure); err != nil || sequence != 0x010203040506 {
		t.Errorf("got %#x, %v", sequence, err)
	}

	if _, err := Parse(secure[:10]); !errors.Is(err, ErrFormat) {
		t.Errorf("too short: got %v", err)
	}

	if _, err := Parse(make([]byte, Overhead+MaxPayload+1)); !errors.Is(err, ErrFormat) {
		t.Errorf("too long: got %v", err)
	}

	for control := range 256 {
		secure[0] = uint8(control)

		_, err := Parse(secure)
		if valid := control == 0 || control == 0x10; valid != (err == nil) {
			t.Errorf("control %#x: got %v", control, err)
		}
	}
}

func TestCipher_Limits(t *testing.T) {
	c := testCipher(t)

	if _, err := c.Seal(Header{}, ControlEncrypted, MaxSequence+1, nil); err == nil {
		t.Error("sequence number is too high")
	}

	if _, err := c.Seal(Header{}, ControlEncrypted, 1, make([]byte, MaxPayload+1)); err == nil {
		t.Error("data is too long")
	}

	if _, err := c.Seal(Header{}, 0x20, 1, nil); !errors.Is(err, ErrControl) {
		t.Errorf("reserved algorithm: got %v", err)
	}

	if _, err := c.Open(Header{}, make([]byte, Overhead-1)); !errors.Is(err, ErrFormat) {
		t.Errorf("too short: got %v", err)
	}

	if _, err := NewCipher(make([]byte, 15)); err == nil {
		t.Error("key is too short")
	}
}
