// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/mobilarte/knx-exp/knx/internal/ipsecure"
)

// Lengths of the secure services without the KNXnet/IP header.
// 03_08_09 KNX IP Secure v01.01.02 AS.pdf
const (
	publicKeySize         = 32
	sessionReqSize        = 8 + publicKeySize
	sessionResSize        = 2 + publicKeySize + ipsecure.MACSize
	sessionAuthSize       = 2 + ipsecure.MACSize
	sessionStatusSize     = 2
	secureWrapperOverhead = 2 + ipsecure.NonceSize + ipsecure.MACSize
)

var errSecureLength = errors.New("secure service has the wrong length")

// A SecureWrapper contains another encrypted KNXnet/IP packet.
// 2.2.1.3 SECURE_WRAPPER
type SecureWrapper struct {
	// Secure session, or 0 for multicast
	SessionID uint16

	// Sequence number for a session, or the time for multicast. Only 48 bits are used.
	Sequence uint64

	// KNX serial number of the sender
	SerialNumber [6]byte

	// Differentiates between multicast packets with the same time. It is 0 in a session.
	Tag uint16

	// Encrypted packet
	Data []byte

	// Encrypted message authentication code
	MAC [ipsecure.MACSize]byte
}

// Service returns the service identifier for secure wrappers.
func (SecureWrapper) Service() ServiceID {
	return SecureWrapperService
}

// Size returns the packed size.
func (wrapper *SecureWrapper) Size() uint {
	return secureWrapperOverhead + uint(len(wrapper.Data))
}

// Pack assembles the service payload in the given buffer.
func (wrapper *SecureWrapper) Pack(buffer []byte) {
	nonce := wrapper.nonce()

	binary.BigEndian.PutUint16(buffer, wrapper.SessionID)
	n := 2 + copy(buffer[2:], nonce[:])
	n += copy(buffer[n:], wrapper.Data)
	copy(buffer[n:], wrapper.MAC[:])
}

// Unpack parses the given service payload in order to initialize the structure.
func (wrapper *SecureWrapper) Unpack(data []byte) (uint, error) {
	// The encrypted packet has at least a header.
	if len(data) < secureWrapperOverhead+headerSize {
		return 0, errSecureLength
	}

	end := len(data) - ipsecure.MACSize

	wrapper.SessionID = binary.BigEndian.Uint16(data)
	wrapper.Sequence = uint64(binary.BigEndian.Uint16(data[2:]))<<32 | uint64(binary.BigEndian.Uint32(data[4:]))
	copy(wrapper.SerialNumber[:], data[8:])
	wrapper.Tag = binary.BigEndian.Uint16(data[14:])
	wrapper.Data = bytes.Clone(data[16:end])
	copy(wrapper.MAC[:], data[end:])

	return uint(len(data)), nil
}

// nonce returns the part of the packet which makes its encryption unique.
func (wrapper *SecureWrapper) nonce() (nonce [ipsecure.NonceSize]byte) {
	binary.BigEndian.PutUint16(nonce[:], uint16(wrapper.Sequence>>32))
	binary.BigEndian.PutUint32(nonce[2:], uint32(wrapper.Sequence))
	copy(nonce[6:], wrapper.SerialNumber[:])
	binary.BigEndian.PutUint16(nonce[12:], wrapper.Tag)

	return nonce
}

// additional returns the part of the packet that is authenticated but not encrypted: the KNXnet/IP header
// and the session identifier. The data must already have its final length.
func (wrapper *SecureWrapper) additional() []byte {
	return secureHeader(SecureWrapperService, wrapper.Size(), uint8(wrapper.SessionID>>8), uint8(wrapper.SessionID))
}

// seal encrypts the packet.
func (wrapper *SecureWrapper) seal(key *ipsecure.Cipher, frame []byte) (err error) {
	wrapper.Data = frame
	wrapper.Data, wrapper.MAC, err = key.Seal(wrapper.nonce(), wrapper.additional(), frame)

	return err
}

// open decrypts and verifies the packet.
func (wrapper *SecureWrapper) open(key *ipsecure.Cipher) ([]byte, error) {
	return key.Open(wrapper.nonce(), wrapper.additional(), wrapper.Data, wrapper.MAC)
}

// secureHeader returns the KNXnet/IP header for a service with the given size, and the following bytes.
func secureHeader(service ServiceID, size uint, following ...byte) []byte {
	header := []byte{headerSize, 0x10}
	header = binary.BigEndian.AppendUint16(header, uint16(service))
	header = binary.BigEndian.AppendUint16(header, uint16(size+headerSize))

	return append(header, following...)
}

// A SessionReq asks a gateway for a secure session.
// 2.2.3.6 SESSION_REQUEST
type SessionReq struct {
	// Control endpoint of the client. Only TCP without an address is allowed.
	Control HostInfo

	// Public key of the client
	PublicKey [publicKeySize]byte
}

// Service returns the service identifier for session requests.
func (SessionReq) Service() ServiceID {
	return SessionReqService
}

// Size returns the packed size.
func (SessionReq) Size() uint {
	return sessionReqSize
}

// Pack assembles the service payload in the given buffer.
func (req *SessionReq) Pack(buffer []byte) {
	req.Control.Pack(buffer)
	copy(buffer[req.Control.Size():], req.PublicKey[:])
}

// Unpack parses the given service payload in order to initialize the structure.
func (req *SessionReq) Unpack(data []byte) (uint, error) {
	if len(data) != sessionReqSize {
		return 0, errSecureLength
	}

	n, err := req.Control.Unpack(data)
	if err != nil {
		return n, err
	}

	return n + uint(copy(req.PublicKey[:], data[n:])), nil
}

// A SessionRes is the response to a SessionReq.
// 2.2.3.7 SESSION_RESPONSE
type SessionRes struct {
	// Identifies the new session
	SessionID uint16

	// Public key of the gateway
	PublicKey [publicKeySize]byte

	// Encrypted message authentication code, proves that the gateway knows the authentication code
	MAC [ipsecure.MACSize]byte
}

// Service returns the service identifier for session responses.
func (SessionRes) Service() ServiceID {
	return SessionResService
}

// Size returns the packed size.
func (SessionRes) Size() uint {
	return sessionResSize
}

// Pack assembles the service payload in the given buffer.
func (res *SessionRes) Pack(buffer []byte) {
	binary.BigEndian.PutUint16(buffer, res.SessionID)
	copy(buffer[2:], res.PublicKey[:])
	copy(buffer[2+publicKeySize:], res.MAC[:])
}

// Unpack parses the given service payload in order to initialize the structure.
func (res *SessionRes) Unpack(data []byte) (uint, error) {
	if len(data) != sessionResSize {
		return 0, errSecureLength
	}

	res.SessionID = binary.BigEndian.Uint16(data)
	copy(res.PublicKey[:], data[2:])
	copy(res.MAC[:], data[2+publicKeySize:])

	return sessionResSize, nil
}

// additional returns the data that the message authentication code protects.
func (res *SessionRes) additional(clientKey [publicKeySize]byte) []byte {
	header := secureHeader(SessionResService, sessionResSize, uint8(res.SessionID>>8), uint8(res.SessionID))

	return appendXOR(header, clientKey, res.PublicKey)
}

// A SessionAuth logs a user in. It may only be sent within a SecureWrapper.
// 2.2.3.8 SESSION_AUTHENTICATE
type SessionAuth struct {
	// User: 1 for the management, 2 to 127 for tunnels
	UserID uint8

	// Encrypted message authentication code, proves that the client knows the password
	MAC [ipsecure.MACSize]byte
}

// Service returns the service identifier for session authentications.
func (SessionAuth) Service() ServiceID {
	return SessionAuthService
}

// Size returns the packed size.
func (SessionAuth) Size() uint {
	return sessionAuthSize
}

// Pack assembles the service payload in the given buffer.
func (auth *SessionAuth) Pack(buffer []byte) {
	buffer[0] = 0
	buffer[1] = auth.UserID
	copy(buffer[2:], auth.MAC[:])
}

// Unpack parses the given service payload in order to initialize the structure.
func (auth *SessionAuth) Unpack(data []byte) (uint, error) {
	if len(data) != sessionAuthSize {
		return 0, errSecureLength
	}

	if data[0] != 0 {
		return 0, errors.New("reserved byte is not 0")
	}

	auth.UserID = data[1]
	copy(auth.MAC[:], data[2:])

	return sessionAuthSize, nil
}

// additional returns the data that the message authentication code protects.
func (auth *SessionAuth) additional(clientKey, serverKey [publicKeySize]byte) []byte {
	return appendXOR(secureHeader(SessionAuthService, sessionAuthSize, 0, auth.UserID), clientKey, serverKey)
}

// appendXOR appends the exclusive or of both keys.
func appendXOR(data []byte, a, b [publicKeySize]byte) []byte {
	for i := range a {
		data = append(data, a[i]^b[i])
	}

	return data
}

// SessionStatusCode describes the state of a secure session. Every code except SessionAuthenticated and
// SessionKeepalive is an error that ends the session.
type SessionStatusCode uint8

const (
	// SessionAuthenticated indicates that the user has been logged in.
	SessionAuthenticated SessionStatusCode = 0x00

	// SessionAuthenticationFailed indicates a wrong user ID or a wrong password.
	SessionAuthenticationFailed SessionStatusCode = 0x01

	// SessionUnauthenticated indicates that the service requires a login.
	SessionUnauthenticated SessionStatusCode = 0x02

	// SessionTimeout indicates that the session has not been used for too long.
	SessionTimeout SessionStatusCode = 0x03

	// SessionKeepalive prevents a timeout.
	SessionKeepalive SessionStatusCode = 0x04

	// SessionClosed indicates that the other side has ended the session.
	SessionClosed SessionStatusCode = 0x05
)

// String returns a string representation of the status code.
func (code SessionStatusCode) String() string {
	switch code {
	case SessionAuthenticated:
		return "Authentication succeeded"
	case SessionAuthenticationFailed:
		return "Authentication failed, the user ID or the password is wrong"
	case SessionUnauthenticated:
		return "Session is not authenticated"
	case SessionTimeout:
		return "Session timed out"
	case SessionKeepalive:
		return "Keepalive"
	case SessionClosed:
		return "Session closed"
	default:
		return fmt.Sprintf("Unknown session status %#02x", uint8(code))
	}
}

// Error implements the error interface.
func (code SessionStatusCode) Error() string {
	return code.String()
}

// A SessionStatus reports the state of a secure session. It may only be sent within a SecureWrapper.
// 2.2.3.9 SESSION_STATUS
type SessionStatus struct {
	Status SessionStatusCode
}

// Service returns the service identifier for session states.
func (SessionStatus) Service() ServiceID {
	return SessionStatusService
}

// Size returns the packed size.
func (SessionStatus) Size() uint {
	return sessionStatusSize
}

// Pack assembles the service payload in the given buffer.
func (status *SessionStatus) Pack(buffer []byte) {
	buffer[0] = uint8(status.Status)
	buffer[1] = 0
}

// Unpack parses the given service payload in order to initialize the structure.
func (status *SessionStatus) Unpack(data []byte) (uint, error) {
	if len(data) != sessionStatusSize {
		return 0, errSecureLength
	}

	status.Status = SessionStatusCode(data[0])

	return sessionStatusSize, nil
}
