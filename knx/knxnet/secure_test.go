// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/mobilarte/knx-exp/knx/internal/ipsecure"
)

func unhex(t *testing.T, text string) []byte {
	t.Helper()

	data, err := hex.DecodeString(strings.ReplaceAll(text, " ", ""))
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// The values are from 03_08_09 KNX IP Secure v01.01.02 AS.pdf, annex A.2 and A.3.
func TestSecure_SpecificationExamples(t *testing.T) {
	clientKey := [32]byte(unhex(t, "0aa227b4fd7a32319ba9960ac036ce0e5c4507b5ae55161f1078b1dcfb3cb631"))
	response := unhex(t, "06 10 09 52 00 38 00 01"+
		"bd f0 99 90 99 23 14 3e f0 a5 de 0b 3b e3 68 7b c5 bd 3c f5 f9 e6 f9 01 69 9c d8 70 ec 1f f8 24"+
		"a9 22 50 5a aa 43 61 63 57 0b d5 49 4c 2d f2 a3")

	var srv Service
	if _, err := Unpack(response, &srv); err != nil {
		t.Fatal(err)
	}

	res := srv.(*SessionRes)

	keys, err := SecureConfig{UserID: 1, Password: "secret", DeviceAuthenticationCode: "trustme"}.keys()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := keys.device.Open([14]byte{}, res.additional(clientKey), nil, res.MAC); err != nil {
		t.Errorf("Session response: %v", err)
	}

	auth := &SessionAuth{UserID: 1}

	_, auth.MAC, err = keys.user.Seal([14]byte{}, auth.additional(clientKey, res.PublicKey), nil)
	if err != nil {
		t.Fatal(err)
	}

	session, err := newCipher(unhex(t, "289426c2912535ba98279a4d1843c487"), nil)
	if err != nil {
		t.Fatal(err)
	}

	wrapper := &SecureWrapper{SessionID: 1, SerialNumber: [6]byte{0, 0xfa, 0x12, 0x34, 0x56, 0x78}, Tag: 0xaffe}
	if err := wrapper.seal(session, AllocAndPack(auth)); err != nil {
		t.Fatal(err)
	}

	want := unhex(t, "06 10 09 50 00 3e 00 01 00 00 00 00 00 00 00 fa 12 34 56 78 af fe"+
		"79 15 a4 f3 6e 6e 42 08 d2 8b 4a 20 7d 8f 35 c0 d1 38 c2 6a 7b 5e 71 69"+
		"52 db a8 e7 e4 bd 80 bd 7d 86 8a 3a e7 87 49 de")
	if got := AllocAndPack(wrapper); !bytes.Equal(got, want) {
		t.Errorf("Session authenticate: got\n% x, want\n% x", got, want)
	}
}

func TestSecure_WrongLength(t *testing.T) {
	for _, tt := range []struct {
		service ServiceID
		length  int
		exact   bool
	}{
		{SecureWrapperService, 38, false},
		{SessionReqService, 40, true},
		{SessionResService, 50, true},
		{SessionAuthService, 18, true},
		{SessionStatusService, 2, true},
	} {
		unpack := func(length int) error {
			body := make([]byte, length)
			if tt.service == SessionReqService && length > 1 {
				body[0], body[1] = 8, 2
			}

			var srv Service

			_, err := Unpack(append(secureHeader(tt.service, uint(length)), body...), &srv)

			return err
		}

		if err := unpack(tt.length); err != nil {
			t.Errorf("Service %v with %d bytes: %v", tt.service, tt.length, err)
		}

		for length := range tt.length {
			if unpack(length) == nil {
				t.Errorf("Service %v with %d bytes should not be accepted", tt.service, length)
			}
		}

		if tt.exact && unpack(tt.length+1) == nil {
			t.Errorf("Service %v with %d bytes should not be accepted", tt.service, tt.length+1)
		}
	}
}

func TestSecureSocket_SequenceLimit(t *testing.T) {
	key, err := ipsecure.NewCipher(make([]byte, 16))
	if err != nil {
		t.Fatal(err)
	}

	secure := &SecureSocket{key: key, sequence: maxSequence + 1}
	if err := secure.Send(&SessionStatus{}); err == nil {
		t.Error("The sequence number must not start again")
	}
}
