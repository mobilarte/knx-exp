// Licensed under the MIT license which can be found in the LICENSE file.

package keyring

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
)

func load(t *testing.T, name, password string) *Keyring {
	t.Helper()

	ring, err := Load("testdata/"+name+".knxkeys", password)
	if err != nil {
		t.Fatal(err)
	}

	return ring
}

func addr(t *testing.T, text string) cemi.IndividualAddr {
	t.Helper()

	address, err := cemi.NewIndividualAddrString(text)
	if err != nil {
		t.Fatal(err)
	}

	return address
}

// The expected values are from the tests of xknx.
func TestLoad_Tunnels(t *testing.T) {
	tests := []struct {
		file, password string
		tunnels        map[string]string
	}{
		{"keyring", "pwd", map[string]string{
			"1.1.4": "user4", "1.1.6": "@zvI1G&_", "1.1.7": "ZvDY-:g#", "1.1.2": "user2",
		}},
		{"testcase", "password", map[string]string{
			"1.0.1": "user1", "1.0.11": "user2", "1.0.12": "user3", "1.0.13": "user4",
		}},
		{"special_chars_secure_tunnel", "test", map[string]string{
			"1.0.2": "tunnel_2", "1.0.3": "tunnel_3", "1.0.4": "tunnel_4", "1.0.5": "tunnel_5", "1.0.6": "tunnel_6",
		}},
	}

	for _, test := range tests {
		ring := load(t, test.file, test.password)

		for address, password := range test.tunnels {
			tunnel, err := ring.Tunnel(addr(t, address))
			if err != nil {
				t.Fatal(err)
			}

			if string(tunnel.Password) != password {
				t.Errorf("%s: wrong password for %s", test.file, address)
			}
		}
	}
}

func TestLoad_Backbone(t *testing.T) {
	for file, want := range map[string]struct{ password, key string }{
		"keyring":  {"pwd", "96f034fccf510760cbd63da0f70d4a9d"},
		"testcase": {"password", "cf89fd0f18f4889783c7ef44ee1f5e14"},
	} {
		backbone := load(t, file, want.password).Backbone
		if backbone == nil {
			t.Fatalf("%s: no backbone", file)
		}

		if hex.EncodeToString([]byte(backbone.Key)) != want.key {
			t.Errorf("%s: wrong backbone key", file)
		}

		if backbone.MulticastAddress != "224.0.23.12" || backbone.Latency != time.Second {
			t.Errorf("%s: unexpected backbone %v", file, backbone)
		}
	}

	if ring := load(t, "special_chars_secure_tunnel", "test"); ring.Backbone != nil {
		t.Error("unexpected backbone")
	}
}

func TestLoad_Groups(t *testing.T) {
	ring := load(t, "DataSecure_only_one_interface", "test")

	if ring.Project != "DataSecure_only" || ring.CreatedBy != "ETS 5.7.7 (Build 1428)" ||
		ring.Created != "2023-02-06T21:17:09" {
		t.Errorf("unexpected description: %v", ring)
	}

	senders := []cemi.IndividualAddr{addr(t, "1.0.1"), addr(t, "1.0.2")}
	want := []Interface{{
		Type: InterfaceTunneling, Address: addr(t, "1.0.4"), Host: addr(t, "1.0.3"),
		Groups: []InterfaceGroup{{65535, nil}, {1, senders}, {3, senders}},
	}}

	if !reflect.DeepEqual(ring.Interfaces, want) {
		t.Errorf("got interfaces %v, want %v", ring.Interfaces, want)
	}

	if len(ring.Groups) != 3 || ring.Groups[2].Address != 65535 {
		t.Fatalf("unexpected groups %v", ring.Groups)
	}

	for _, group := range ring.Groups {
		if len(group.Key) != 16 {
			t.Errorf("%v: key has %d bytes", group.Address, len(group.Key))
		}
	}

	// Secure group addresses do not mean that the tunnel is secure, too.
	if _, err := ring.Interfaces[0].SecureConfig(); err == nil {
		t.Error("expected an error for a plain tunnel")
	}
}

func TestLoad_USB(t *testing.T) {
	ring := load(t, "DataSecure_usb", "test")
	want := []Interface{{
		Type: InterfaceUSB, Address: addr(t, "1.0.12"),
		Groups: []InterfaceGroup{{65535, []cemi.IndividualAddr{addr(t, "1.0.4")}}},
	}}

	if !reflect.DeepEqual(ring.Interfaces, want) {
		t.Errorf("got interfaces %v, want %v", ring.Interfaces, want)
	}

	if _, err := ring.Tunnel(addr(t, "1.0.12")); err == nil {
		t.Error("expected an error for a USB interface")
	}
}

func TestLoad_Devices(t *testing.T) {
	want := []Device{{addr(t, "1.1.0"), 108}, {addr(t, "1.1.10"), 0}, {addr(t, "1.1.11"), 0}}

	if ring := load(t, "keyring", "pwd"); !reflect.DeepEqual(ring.Devices, want) {
		t.Errorf("got devices %v, want %v", ring.Devices, want)
	}
}

func TestKeyring_Tunnels(t *testing.T) {
	ring := load(t, "keyring", "pwd")

	if tunnels := ring.Tunnels(addr(t, "1.1.0")); len(tunnels) != 8 {
		t.Errorf("got %d tunnels, want 8", len(tunnels))
	}

	if tunnels := ring.Tunnels(addr(t, "1.1.99")); len(tunnels) != 0 {
		t.Errorf("got %d tunnels of an unknown gateway", len(tunnels))
	}

	if _, err := ring.Tunnel(addr(t, "1.1.99")); err == nil {
		t.Error("expected an error for an unknown tunnel")
	}
}

func TestInterface_SecureConfig(t *testing.T) {
	tunnel, err := load(t, "testcase", "password").Tunnel(addr(t, "1.0.11"))
	if err != nil {
		t.Fatal(err)
	}

	config, err := tunnel.SecureConfig()
	if err != nil {
		t.Fatal(err)
	}

	if config.UserID != 4 || config.Password != "user2" || config.SkipDeviceAuthentication ||
		config.DeviceAuthenticationCode != "authenticationcode" {
		t.Errorf("unexpected configuration for user %d", config.UserID)
	}
}

func TestLoad_Errors(t *testing.T) {
	if _, err := Load("testdata/testcase.knxkeys", "wrong"); !errors.Is(err, ErrSignature) {
		t.Errorf("wrong password: got %v", err)
	}

	if _, err := Load("testdata/missing.knxkeys", "password"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: got %v", err)
	}
}

func TestParse_Modified(t *testing.T) {
	data, err := os.ReadFile("testdata/testcase.knxkeys")
	if err != nil {
		t.Fatal(err)
	}

	// Deriving the key each time would make the test slow.
	key, err := deriveKey("password")
	if err != nil {
		t.Fatal(err)
	}

	// The layout of the file is not signed.
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if _, err := parse([]byte(strings.ReplaceAll(text, "\n", "\r\n\t")), key); err != nil {
		t.Errorf("other layout: %v", err)
	}

	for _, change := range [][2]string{
		{`UserID="3"`, `UserID="4"`},
		{`Host="1.0.0" UserID="3"`, `UserID="3"`},
		{`Created="2022`, `Created="2023`},
		{`<Devices>`, `<Devices><Device IndividualAddress="1.0.9" />`},
		{`Signature="h5I`, `Signature="h5J`},
		{`Signature="h5Ita0GubfkRagLGNpvOnw=="`, `Signature=""`},
		{`Signature="h5Ita0GubfkRagLGNpvOnw=="`, ``},
	} {
		modified := strings.Replace(text, change[0], change[1], 1)
		if modified == text {
			t.Fatalf("%q not found", change[0])
		}

		if _, err := parse([]byte(modified), key); !errors.Is(err, ErrSignature) {
			t.Errorf("%q: got %v, want %v", change[1], err, ErrSignature)
		}
	}
}

func TestParse_NoKeyring(t *testing.T) {
	for _, text := range []string{"", "text", "<Other />", "<Keyring>", "<Keyring></Other>", "\xef\xbb\xbf"} {
		if _, err := parse([]byte(text), make([]byte, keySize)); err == nil || errors.Is(err, ErrSignature) {
			t.Errorf("%q: got %v", text, err)
		}
	}
}

// testFile creates keyrings with a valid signature.
type testFile struct{ key []byte }

func newTestFile(t *testing.T) testFile {
	t.Helper()

	key, err := pbkdf2.Key(sha256.New, "test", []byte("1.keyring.ets.knx.org"), 65536, 16)
	if err != nil {
		t.Fatal(err)
	}

	return testFile{key}
}

func (file testFile) encrypt(t *testing.T, data string) string {
	t.Helper()

	block, err := aes.NewCipher(file.key)
	if err != nil {
		t.Fatal(err)
	}

	vector := sha256.Sum256([]byte("now"))
	encrypted := make([]byte, len(data))
	cipher.NewCBCEncrypter(block, vector[:16]).CryptBlocks(encrypted, []byte(data))

	return base64.StdEncoding.EncodeToString(encrypted)
}

func (file testFile) parse(t *testing.T, content string) (*Keyring, error) {
	t.Helper()

	const format = `<Keyring Created="now" Signature="%s" xmlns="http://knx.org/xml/keyring/1">%s</Keyring>`

	_, signature, err := sign(fmt.Appendf(nil, format, "", content), file.key)
	if err != nil {
		t.Fatal(err)
	}

	return parse(fmt.Appendf(nil, format, base64.StdEncoding.EncodeToString(signature), content), file.key)
}

func TestParse_Passwords(t *testing.T) {
	file := newTestFile(t)

	for _, test := range []struct {
		data, want string
		valid      bool
	}{
		{"12345678" + "secret\x02\x02", "secret", true},
		{"12345678" + "s\u00e4cret\x01", "s\u00e4cret", true},
		{"12345678" + strings.Repeat("\x08", 8), "", true},
		{"12345678" + "password" + strings.Repeat("\x10", 16), "password", true},
		{"12345678" + "secret\x01\x02", "", false},
		{"12345678" + "secret\x00\x00", "", false},
		{"12345678" + "dev" + strings.Repeat("\x15", 21), "dev", true},
		{"1234567" + strings.Repeat("\x09", 9), "", false},
		{strings.Repeat("\x19", 32), "", false},
		{strings.Repeat("\xff", 16), "", false},
	} {
		ring, err := file.parse(t, `<Interface Type="Tunneling" IndividualAddress="1.0.1" UserID="2" Password="`+
			file.encrypt(t, test.data)+`" />`)

		if (err == nil) != test.valid {
			t.Errorf("%q: got error %v", test.data, err)
		} else if test.valid && string(ring.Interfaces[0].Password) != test.want {
			t.Errorf("%q: got %q", test.data, string(ring.Interfaces[0].Password))
		}
	}
}

func TestParse_InvalidValues(t *testing.T) {
	file := newTestFile(t)
	long := file.encrypt(t, strings.Repeat("k", 32))

	for _, content := range []string{
		`<Backbone Latency="soon" />`,
		`<Backbone Key="%" />`,
		`<Backbone Key="` + long + `" />`,
		`<Interface IndividualAddress="16.0.1" />`,
		`<Interface />`,
		`<Interface IndividualAddress="1.0.1" Host="x" />`,
		`<Interface IndividualAddress="1.0.1" UserID="256" />`,
		`<Interface IndividualAddress="1.0.1" Password="AAAA" />`,
		`<Interface IndividualAddress="1.0.1" Authentication="AAAA" />`,
		`<Interface IndividualAddress="1.0.1"><Group Address="65536" /></Interface>`,
		`<Interface IndividualAddress="1.0.1"><Group Address="1" Senders="1.0.2 x" /></Interface>`,
		`<GroupAddresses><Group Address="0" Key="` + long + `" /></GroupAddresses>`,
		`<GroupAddresses><Group Address="1" /></GroupAddresses>`,
		`<GroupAddresses><Group Address="1" Key="` + long + `" /></GroupAddresses>`,
		`<Devices><Device /></Devices>`,
		`<Devices><Device IndividualAddress="1.0.1" SequenceNumber="-1" /></Devices>`,
		`<Devices><Device IndividualAddress="1.0.1" SequenceNumber="281474976710656" /></Devices>`,
	} {
		if _, err := file.parse(t, content); err == nil || errors.Is(err, ErrSignature) {
			t.Errorf("%s: got %v", content, err)
		}
	}

	ring, err := file.parse(t, `<Backbone MulticastAddress="224.0.23.12" /><Devices>
		<Device IndividualAddress="1.0.1" SequenceNumber="281474976710655" /></Devices>`)
	if err != nil {
		t.Fatal(err)
	}

	if ring.Backbone.Key != nil || ring.Devices[0].SequenceNumber != 1<<48-1 {
		t.Errorf("unexpected content %v", ring)
	}
}

func TestKeyring_HiddenWhenPrinted(t *testing.T) {
	ring := &Keyring{
		Backbone:   &Backbone{Key: Key("secret")},
		Interfaces: []Interface{{Password: "secret", DeviceAuthenticationCode: "secret"}},
		Groups:     []Group{{1, Key("secret")}},
	}

	for _, format := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
		for _, value := range []any{ring, *ring, ring.Backbone, ring.Interfaces[0], ring.Groups[0], ring.Interfaces} {
			text := fmt.Sprintf(format, value)

			for _, secret := range []string{"secret", hex.EncodeToString([]byte("secret")), "115 101", "0x73, 0x65"} {
				if strings.Contains(text, secret) {
					t.Errorf("%s reveals the secret: %s", format, text)
				}
			}
		}
	}

	if !bytes.Equal([]byte(ring.Backbone.Key), []byte("secret")) {
		t.Error("the key itself has changed")
	}
}

func TestKeyring_DataSecureConfig(t *testing.T) {
	config, err := load(t, "DataSecure_only_one_interface", "test").DataSecureConfig(addr(t, "1.0.4"))
	if err != nil {
		t.Fatal(err)
	}

	if len(config.Keys) != 3 || len(config.Keys[65535]) != 16 {
		t.Errorf("unexpected keys: %v", config)
	}

	want := map[cemi.IndividualAddr]uint64{addr(t, "1.0.1"): 0, addr(t, "1.0.2"): 0}
	if !reflect.DeepEqual(config.Senders, want) {
		t.Errorf("got senders %v, want %v", config.Senders, want)
	}

	// This file also has devices, but they are not senders.
	ring := load(t, "keyring", "pwd")

	config, err = ring.DataSecureConfig(addr(t, "1.1.1"))
	if err != nil {
		t.Fatal(err)
	}

	want = map[cemi.IndividualAddr]uint64{addr(t, "1.1.12"): 0}
	if !reflect.DeepEqual(config.Senders, want) {
		t.Errorf("got senders %v, want %v", config.Senders, want)
	}

	ring.Devices = append(ring.Devices, Device{addr(t, "1.1.12"), 77})

	if config, err = ring.DataSecureConfig(addr(t, "1.1.1")); err != nil || config.Senders[addr(t, "1.1.12")] != 77 {
		t.Errorf("sequence number of the sender is missing: %v, %v", config, err)
	}

	for _, address := range []string{"1.1.2", "1.1.99"} {
		if _, err := ring.DataSecureConfig(addr(t, address)); err == nil {
			t.Errorf("expected an error for %s", address)
		}
	}
}

func TestBackbone_SecureConfig(t *testing.T) {
	config, err := load(t, "keyring", "pwd").Backbone.SecureConfig()
	if err != nil {
		t.Fatal(err)
	}

	if hex.EncodeToString(config.BackboneKey) != "96f034fccf510760cbd63da0f70d4a9d" || config.Latency != time.Second {
		t.Errorf("unexpected configuration %v", config)
	}

	for _, backbone := range []*Backbone{nil, {}} {
		if _, err := backbone.SecureConfig(); err == nil {
			t.Error("expected an error without a key")
		}
	}
}
