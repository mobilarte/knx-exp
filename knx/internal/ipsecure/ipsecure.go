// Licensed under the MIT license which can be found in the LICENSE file.

// Package ipsecure contains the cryptography of KNX IP Secure.
// 03_08_09 KNX IP Secure v01.01.02 AS.pdf
package ipsecure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	// KeySize is the length of all keys in bytes (AES-128).
	KeySize = 16

	// MACSize is the length of a message authentication code in bytes.
	MACSize = aes.BlockSize

	// NonceSize is the length of the sequence information, the serial number and the message tag.
	NonceSize = 14

	// MaxPayload is the maximum length of an encrypted payload. Only one byte of the counter is
	// available for the blocks, and the first one is used for the message authentication code.
	// 2.2.1.3.2 Confidentiality and authentication
	MaxPayload = 255 * aes.BlockSize
)

// Number of iterations for deriving a key from a password.
const iterations = 65536

var (
	// ErrPayloadLength indicates that the payload cannot be encrypted or decrypted.
	ErrPayloadLength = errors.New("payload is too long for encryption")

	// ErrAuthentication indicates a wrong message authentication code.
	ErrAuthentication = errors.New("message authentication code is not valid")
)

// UserKey derives the key of a user from the password.
// 2.3.1.4 PID_PASSWORD_HASHES
func UserKey(password string) ([]byte, error) {
	return derive(password, "user-password.1.secure.ip.knx.org")
}

// DeviceKey derives the key of a device from its authentication code.
// 2.3.1.3 PID_DEVICE_AUTHENTICATION_CODE
func DeviceKey(code string) ([]byte, error) {
	return derive(code, "device-authentication-code.1.secure.ip.knx.org")
}

func derive(password, salt string) ([]byte, error) {
	latin, err := latin1(password)
	if err != nil {
		return nil, err
	}

	return pbkdf2.Key(sha256.New, latin, []byte(salt), iterations, KeySize)
}

// latin1 converts the text to ISO 8859-1. The specification does not mention an encoding, xknx uses this
// one. The error must not contain any part of the text, as it is a password.
func latin1(text string) (string, error) {
	latin := make([]byte, 0, len(text))

	for _, char := range text {
		if char > 0xff {
			return "", errors.New("password contains a character that is not supported")
		}

		latin = append(latin, byte(char))
	}

	return string(latin), nil
}

// SessionKey derives the key of a session from the shared secret of the key exchange.
// 2.2.3.1.2 Calculating the session key
func SessionKey(sharedSecret []byte) []byte {
	hash := sha256.Sum256(sharedSecret)

	return hash[:KeySize]
}

// A Cipher encrypts and authenticates data with AES-128. It is a variant of CCM with a counter and a
// first block that are specific to KNX.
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

// Seal encrypts the payload. It returns the encrypted payload and the encrypted message authentication
// code, which also protects the additional data. A nonce must not be used twice with the same key.
func (c *Cipher) Seal(nonce [NonceSize]byte, additional, payload []byte) ([]byte, [MACSize]byte, error) {
	if len(payload) > MaxPayload {
		return nil, [MACSize]byte{}, ErrPayloadLength
	}

	mac := c.mac(nonce, additional, payload)
	encrypted := make([]byte, len(payload))

	stream := c.stream(nonce)
	stream.XORKeyStream(mac[:], mac[:])
	stream.XORKeyStream(encrypted, payload)

	return encrypted, mac, nil
}

// Open decrypts the payload. It returns ErrAuthentication and no payload if the message authentication
// code does not match.
func (c *Cipher) Open(
	nonce [NonceSize]byte, additional, encrypted []byte, encryptedMAC [MACSize]byte,
) ([]byte, error) {
	if len(encrypted) > MaxPayload {
		return nil, ErrPayloadLength
	}

	var received [MACSize]byte

	payload := make([]byte, len(encrypted))

	stream := c.stream(nonce)
	stream.XORKeyStream(received[:], encryptedMAC[:])
	stream.XORKeyStream(payload, encrypted)

	mac := c.mac(nonce, additional, payload)
	if subtle.ConstantTimeCompare(mac[:], received[:]) != 1 {
		return nil, ErrAuthentication
	}

	return payload, nil
}

// stream generates the key stream, starting with the block for the message authentication code.
func (c *Cipher) stream(nonce [NonceSize]byte) cipher.Stream {
	var counter [aes.BlockSize]byte

	copy(counter[:], nonce[:])
	counter[NonceSize] = 0xff

	return cipher.NewCTR(c.block, counter[:])
}

// mac calculates the CBC-MAC.
func (c *Cipher) mac(nonce [NonceSize]byte, additional, payload []byte) [MACSize]byte {
	length := aes.BlockSize + 2 + len(additional) + len(payload)
	padding := (aes.BlockSize - length%aes.BlockSize) % aes.BlockSize

	blocks := make([]byte, 0, length+padding)
	blocks = append(blocks, nonce[:]...)
	blocks = binary.BigEndian.AppendUint16(blocks, uint16(len(payload)))
	blocks = binary.BigEndian.AppendUint16(blocks, uint16(len(additional)))
	blocks = append(blocks, additional...)
	blocks = append(blocks, payload...)
	blocks = append(blocks, make([]byte, padding)...)

	var mac [MACSize]byte

	cipher.NewCBCEncrypter(c.block, mac[:]).CryptBlocks(blocks, blocks)
	copy(mac[:], blocks[len(blocks)-MACSize:])

	return mac
}
