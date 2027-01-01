// Licensed under the MIT license which can be found in the LICENSE file.

// Package datasecure contains the cryptography of KNX Data Secure.
// 03_03_07 Application Layer v02.01.01 AS.pdf
// 5 Secure Application Layer
package datasecure

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	// KeySize is the length of all keys in bytes (AES-128).
	KeySize = 16

	// Overhead is the number of bytes in front of and behind the protected data: the control field, the
	// sequence number and the message authentication code.
	Overhead = 1 + sequenceSize + macSize

	// MaxSequence is the highest sequence number.
	MaxSequence = 1<<48 - 1

	// MaxPayload is the maximum length of the protected data, which is more than fits into a frame.
	MaxPayload = 255

	sequenceSize = 6
	macSize      = 4

	// Application control field of all secure telegrams.
	secureAPCI = 0x3f1
)

// Values of the security control field for S-A_Data, without the flags for the tool key and for system
// broadcasts.
// 5.2.1.2 Secure APDU, figure 106
const (
	ControlAuthenticated uint8 = 0x00
	ControlEncrypted     uint8 = 0x10
)

var (
	// ErrFormat indicates that the secure data is too short or too long.
	ErrFormat = errors.New("secure data has an invalid length")

	// ErrControl indicates a security control field that is not supported.
	ErrControl = errors.New("security control field is not supported")

	// ErrAuthentication indicates a wrong message authentication code.
	ErrAuthentication = errors.New("message authentication code is not valid")
)

// Header contains the parts of a frame that are protected, but not encrypted.
type Header struct {
	Source, Destination uint16

	// AddressType contains the address type and the extended frame format (EFF).
	AddressType uint8

	// Transport is the transport control field, with the lower two bits cleared.
	Transport uint8
}

// A Cipher encrypts and authenticates data with a key.
type Cipher struct {
	block cipher.Block
}

// NewCipher creates a Cipher with the given key.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("key has %d instead of %d bytes", len(key), KeySize)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	return &Cipher{block}, nil
}

// Parse returns the sequence number of the secure data, which is not authenticated yet. It rejects control
// fields that must not be used for group communication: with the tool key, for system broadcasts, other
// services and reserved values.
func Parse(secure []byte) (sequence uint64, err error) {
	if len(secure) < Overhead || len(secure) > Overhead+MaxPayload {
		return 0, ErrFormat
	}

	if secure[0] != ControlAuthenticated && secure[0] != ControlEncrypted {
		return 0, ErrControl
	}

	var number [8]byte

	copy(number[8-sequenceSize:], secure[1:])

	return binary.BigEndian.Uint64(number[:]), nil
}

// Seal protects the data. A sequence number must not be used twice with the same key and source.
// 5.1.3.4.2 and 5.1.3.5.2 Message generation
func (c *Cipher) Seal(header Header, control uint8, sequence uint64, data []byte) ([]byte, error) {
	if len(data) > MaxPayload || sequence > MaxSequence {
		return nil, ErrFormat
	}

	number := binary.BigEndian.AppendUint64(nil, sequence)[8-sequenceSize:]

	secure := make([]byte, 0, Overhead+len(data))
	secure = append(secure, control)
	secure = append(secure, number...)
	secure = append(secure, data...)
	secure = append(secure, make([]byte, macSize)...)

	payload, mac := secure[1+sequenceSize:len(secure)-macSize], secure[len(secure)-macSize:]

	calculated, err := c.mac(header, control, number, payload)
	if err != nil {
		return nil, err
	}

	copy(mac, calculated)
	c.crypt(header, control, number, mac, payload)

	return secure, nil
}

// Open verifies the secure data and returns the original data. The caller has to check the sequence number.
// 5.1.3.4.2 and 5.1.3.5.2 Message verification
func (c *Cipher) Open(header Header, secure []byte) ([]byte, error) {
	if len(secure) < Overhead || len(secure) > Overhead+MaxPayload {
		return nil, ErrFormat
	}

	control, number := secure[0], secure[1:1+sequenceSize]
	payload := bytes.Clone(secure[1+sequenceSize : len(secure)-macSize])
	received := bytes.Clone(secure[len(secure)-macSize:])

	c.crypt(header, control, number, received, payload)

	calculated, err := c.mac(header, control, number, payload)
	if err != nil {
		return nil, err
	}

	if subtle.ConstantTimeCompare(calculated, received) != 1 {
		return nil, ErrAuthentication
	}

	return payload, nil
}

// algorithm removes the flag for the tool key, which has no influence on the calculation.
func algorithm(control uint8) uint8 {
	return control &^ 0x80
}

// crypt encrypts or decrypts the message authentication code and the payload. Unlike in CCM, the payload
// continues in the first block of the key stream.
// 5.1.3.2 Common requirements, figure 102
func (c *Cipher) crypt(header Header, control uint8, number, mac, payload []byte) {
	if algorithm(control) != ControlEncrypted {
		return
	}

	counter := make([]byte, 0, aes.BlockSize)
	counter = append(counter, number...)
	counter = binary.BigEndian.AppendUint16(counter, header.Source)
	counter = binary.BigEndian.AppendUint16(counter, header.Destination)
	counter = append(counter, 0, 0, 0, 0, 1, 0)

	stream := cipher.NewCTR(c.block, counter)
	stream.XORKeyStream(mac, mac)
	stream.XORKeyStream(payload, payload)
}

// mac calculates the message authentication code.
// 5.1.3.2 Common requirements, figure 100
func (c *Cipher) mac(header Header, control uint8, number, payload []byte) ([]byte, error) {
	var encrypted, additional int

	switch algorithm(control) {
	case ControlEncrypted:
		encrypted, additional = len(payload), 1
	case ControlAuthenticated:
		// The payload is part of the additional data, which directly precedes it.
		encrypted, additional = 0, 1+len(payload)
	default:
		return nil, ErrControl
	}

	blocks := make([]byte, 0, 3*aes.BlockSize+len(payload))
	blocks = append(blocks, number...)
	blocks = binary.BigEndian.AppendUint16(blocks, header.Source)
	blocks = binary.BigEndian.AppendUint16(blocks, header.Destination)
	blocks = append(blocks, 0, header.AddressType, header.Transport|secureAPCI>>8, secureAPCI&0xff, 0, byte(encrypted))
	blocks = binary.BigEndian.AppendUint16(blocks, uint16(additional))
	blocks = append(blocks, control)
	blocks = append(blocks, payload...)

	for len(blocks)%aes.BlockSize != 0 {
		blocks = append(blocks, 0)
	}

	cipher.NewCBCEncrypter(c.block, make([]byte, aes.BlockSize)).CryptBlocks(blocks, blocks)

	return blocks[len(blocks)-aes.BlockSize:][:macSize], nil
}
