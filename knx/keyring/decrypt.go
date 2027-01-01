// Licensed under the MIT license which can be found in the LICENSE file.

package keyring

import (
	"bytes"
	"cmp"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
)

const (
	keySize    = 16
	salt       = "1.keyring.ets.knx.org"
	iterations = 65536

	// Random bytes in front of each password, so that equal passwords look different.
	prefixSize = 8
)

var errDecrypt = errors.New("encrypted value is not valid")

// A decrypter decrypts the values of a keyring with AES-128 in CBC mode.
type decrypter struct {
	block  cipher.Block
	vector []byte
}

// deriveKey is slow on purpose.
func deriveKey(password string) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, []byte(salt), iterations, keySize)
}

// newDecrypter verifies the signature of the file before it creates the decrypter.
func newDecrypter(data, key []byte) (*decrypter, error) {
	created, err := verify(data, key)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	vector := sha256.Sum256([]byte(created))

	return &decrypter{block, vector[:aes.BlockSize]}, nil
}

// decrypt returns the decrypted value, which has at least one block.
func (crypt *decrypter) decrypt(text string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, errDecrypt
	}

	cipher.NewCBCDecrypter(crypt.block, crypt.vector).CryptBlocks(data, data)

	return data, nil
}

func (crypt *decrypter) key(text string) (Key, error) {
	data, err := crypt.decrypt(text)
	if err != nil || len(data) != keySize {
		return nil, errDecrypt
	}

	return data, nil
}

// password returns an empty password if the attribute is missing.
func (crypt *decrypter) password(text string) (Password, error) {
	if text == "" {
		return "", nil
	}

	data, err := crypt.decrypt(text)
	if err != nil {
		return "", err
	}

	// Each byte of the padding contains its length. It may be longer than a block, as ETS fills short
	// passwords up to 32 bytes.
	padding := int(data[len(data)-1])
	end := len(data) - padding

	if padding == 0 || end < prefixSize {
		return "", errDecrypt
	}

	if !bytes.Equal(data[end:], bytes.Repeat([]byte{byte(padding)}, padding)) {
		return "", errDecrypt
	}

	return Password(data[prefixSize:end]), nil
}

// verify checks the signature and returns the creation time.
func verify(data, key []byte) (created string, err error) {
	root, hash, err := sign(data, key)
	if err != nil {
		return "", err
	}

	signature, err := base64.StdEncoding.DecodeString(attribute(root, "Signature"))
	if err != nil || subtle.ConstantTimeCompare(hash, signature) != 1 {
		return "", ErrSignature
	}

	return attribute(root, "Created"), nil
}

// sign calculates the signature. It is the hash of all elements, their attributes in alphabetical order, and
// the key. Spaces between the elements are not part of it.
func sign(data, key []byte) (root xml.StartElement, signature []byte, err error) {
	var signed bytes.Buffer

	decoder := xml.NewDecoder(bytes.NewReader(data))

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return root, nil, fmt.Errorf("keyring is not valid: %w", err)
		}

		switch element := token.(type) {
		case xml.StartElement:
			if root.Name.Local == "" {
				root = element
			}

			signElement(&signed, element)
		case xml.EndElement:
			signed.WriteByte(2)
		}
	}

	if root.Name.Local != "Keyring" {
		return root, nil, errors.New("file is not a keyring")
	}

	signString(&signed, base64.StdEncoding.EncodeToString(key))

	hash := sha256.Sum256(signed.Bytes())

	return root, hash[:aes.BlockSize], nil
}

func attribute(element xml.StartElement, name string) string {
	for _, attr := range element.Attr {
		if attr.Name.Local == name {
			return attr.Value
		}
	}

	return ""
}

func signElement(signed *bytes.Buffer, element xml.StartElement) {
	signed.WriteByte(1)
	signString(signed, element.Name.Local)

	slices.SortFunc(element.Attr, func(a, b xml.Attr) int { return cmp.Compare(a.Name.Local, b.Name.Local) })

	for _, attr := range element.Attr {
		if attr.Name.Local != "xmlns" && attr.Name.Local != "Signature" {
			signString(signed, attr.Name.Local)
			signString(signed, attr.Value)
		}
	}
}

// signString writes the length as a single byte. For texts of more than 255 bytes, this is the lowest byte
// of the length. We have no such file, and only know this from Calimero (https://github.com/calimero-project).
func signString(signed *bytes.Buffer, text string) {
	signed.WriteByte(byte(len(text)))
	signed.WriteString(text)
}
