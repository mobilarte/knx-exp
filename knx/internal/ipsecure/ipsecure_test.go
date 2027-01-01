// Licensed under the MIT license which can be found in the LICENSE file.

package ipsecure

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

func unhex(t *testing.T, text string) []byte {
	t.Helper()

	data, err := hex.DecodeString(strings.ReplaceAll(text, " ", ""))
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// The values are from 03_08_09 KNX IP Secure v01.01.02 AS.pdf, 2.3.1.4.3 and annex A.
func TestKeys(t *testing.T) {
	for _, tt := range []struct {
		name   string
		derive func(string) ([]byte, error)
		text   string
		want   string
	}{
		{"user", UserKey, "secret", "03 fc ed b6 66 60 25 1e c8 1a 1a 71 69 01 69 6a"},
		{"user without password", UserKey, "", "e9 c3 04 b9 14 a3 51 75 fd 7d 1c 67 3a b5 2f e1"},
		{"device", DeviceKey, "trustme", "e1 58 e4 01 20 47 bd 6c c4 1a af bc 5c 04 c1 fc"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			key, err := tt.derive(tt.text)
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(key, unhex(t, tt.want)) {
				t.Errorf("Got % x, want %s", key, tt.want)
			}
		})
	}

	secret := unhex(t, "d8 01 52 52 17 61 8f 0d a9 0a 4f f2 21 48 ae e0 ff 4c 19 b4 30 e8 08 12 23 ff e9 9c 81 a9 8b 05")
	if key := SessionKey(secret); !bytes.Equal(key, unhex(t, "28 94 26 c2 91 25 35 ba 98 27 9a 4d 18 43 c4 87")) {
		t.Errorf("Got session key % x", key)
	}
}

func TestUserKey_Encoding(t *testing.T) {
	if latin, err := latin1("Zürich"); err != nil || latin != "Z\xfcrich" {
		t.Errorf("Got %q and error %v", latin, err)
	}

	if _, err := UserKey("geheim€"); err == nil || strings.Contains(err.Error(), "geheim") {
		t.Errorf("Got error %v", err)
	}
}

// The values are from 03_08_09 KNX IP Secure v01.01.02 AS.pdf, annex A.
func TestCipher(t *testing.T) {
	const (
		xor     = "b7 52 be 24 64 59 26 0f 6b 0c 48 01 fb d5 a6 75 99 f8 3b 40 57 b3 ef 1e 79 e4 69 ac 17 23 4e 15"
		session = "28 94 26 c2 91 25 35 ba 98 27 9a 4d 18 43 c4 87"
	)

	for _, tt := range []struct {
		name, key, nonce, additional, payload, encrypted, mac string
	}{
		{
			"session response", "e1 58 e4 01 20 47 bd 6c c4 1a af bc 5c 04 c1 fc", "",
			"06 10 09 52 00 38 00 01" + xor, "", "",
			"a9 22 50 5a aa 43 61 63 57 0b d5 49 4c 2d f2 a3",
		},
		{
			"session authenticate", "03 fc ed b6 66 60 25 1e c8 1a 1a 71 69 01 69 6a", "",
			"06 10 09 53 00 18 00 01" + xor, "", "",
			"1f 1d 59 ea 9f 12 a1 52 e5 d9 72 7f 08 46 2c de",
		},
		{
			"wrapped session authenticate", session, "00 00 00 00 00 00 00 fa 12 34 56 78 af fe",
			"06 10 09 50 00 3e 00 01",
			"06 10 09 53 00 18 00 01 1f 1d 59 ea 9f 12 a1 52 e5 d9 72 7f 08 46 2c de",
			"79 15 a4 f3 6e 6e 42 08 d2 8b 4a 20 7d 8f 35 c0 d1 38 c2 6a 7b 5e 71 69",
			"52 db a8 e7 e4 bd 80 bd 7d 86 8a 3a e7 87 49 de",
		},
		{
			"wrapped session status", session, "00 00 00 00 00 00 00 fa aa aa aa aa af fe",
			"06 10 09 50 00 2e 00 01", "06 10 09 54 00 08 00 00", "26 15 6d b5 c7 49 88 8f",
			"a3 73 c3 e0 b4 bd e4 49 7c 39 5e 4b 1c 2f 46 a1",
		},
		{
			"wrapped routing indication", "00 01 02 03 04 05 06 07 08 09 0a 0b 0c 0d 0e 0f",
			"c0 c1 c2 c3 c4 c5 00 fa 12 34 56 78 af fe", "06 10 09 50 00 37 00 00",
			"06 10 05 30 00 11 29 00 bc d0 11 59 0a de 01 00 81",
			"b7 ee 7e 8a 1c 2f 7b ba be c7 75 fd 6e 10 d0 bc 4b",
			"72 12 a0 3a aa e4 9d a8 56 89 77 4c 1d 2b 4d a4",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, err := NewCipher(unhex(t, tt.key))
			if err != nil {
				t.Fatal(err)
			}

			var nonce [NonceSize]byte

			copy(nonce[:], unhex(t, tt.nonce))

			additional, payload := unhex(t, tt.additional), unhex(t, tt.payload)

			encrypted, mac, err := c.Seal(nonce, additional, payload)
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(encrypted, unhex(t, tt.encrypted)) {
				t.Errorf("Got encrypted payload % x, want %s", encrypted, tt.encrypted)
			}

			if !bytes.Equal(mac[:], unhex(t, tt.mac)) {
				t.Errorf("Got MAC % x, want %s", mac, tt.mac)
			}

			opened, err := c.Open(nonce, additional, encrypted, mac)
			if err != nil || !bytes.Equal(opened, payload) {
				t.Errorf("Got payload % x and error %v", opened, err)
			}

			checkTampering(t, c, nonce, additional, encrypted, mac)
		})
	}
}

// Every changed bit must be noticed.
func checkTampering(
	t *testing.T, c *Cipher, nonce [NonceSize]byte, additional, encrypted []byte, mac [MACSize]byte,
) {
	t.Helper()

	for name, part := range map[string][]byte{
		"nonce": nonce[:], "additional data": additional, "payload": encrypted, "MAC": mac[:],
	} {
		for i := range len(part) * 8 {
			part[i/8] ^= 1 << (i % 8)

			if opened, err := c.Open(nonce, additional, encrypted, mac); err != ErrAuthentication || opened != nil {
				t.Errorf("Bit %d of the %s changed: got % x and error %v", i, name, opened, err)
			}

			part[i/8] ^= 1 << (i % 8)
		}
	}
}

func TestCipher_Length(t *testing.T) {
	c, err := NewCipher(make([]byte, KeySize))
	if err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte{0x5a}, MaxPayload)

	encrypted, mac, err := c.Seal([NonceSize]byte{}, nil, payload)
	if err != nil {
		t.Fatal(err)
	}

	if opened, err := c.Open([NonceSize]byte{}, nil, encrypted, mac); err != nil || !bytes.Equal(opened, payload) {
		t.Errorf("Unexpected payload or error %v", err)
	}

	if _, _, err := c.Seal([NonceSize]byte{}, nil, append(payload, 0)); err != ErrPayloadLength {
		t.Errorf("Seal: got error %v", err)
	}

	if _, err := c.Open([NonceSize]byte{}, nil, append(encrypted, 0), mac); err != ErrPayloadLength {
		t.Errorf("Open: got error %v", err)
	}

	if _, err := NewCipher(make([]byte, 32)); err == nil {
		t.Error("A key with 32 bytes should not be accepted")
	}
}
