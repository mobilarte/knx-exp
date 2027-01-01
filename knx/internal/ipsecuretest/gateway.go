// Licensed under the MIT license which can be found in the LICENSE file.

// Package ipsecuretest contains a gateway with KNX IP Secure for tests. It assembles its packets without
// the code of the client, so that the same mistake on both sides is noticed.
package ipsecuretest

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mobilarte/knx-exp/knx/internal/ipsecure"
)

// Credentials of the gateway. They only exist here.
const (
	UserID     = 2
	Password   = "user password"
	DeviceCode = "device code"
)

const sessionID = 0x0102

// Gateway accepts secure sessions on the loopback interface.
type Gateway struct {
	Address string

	// Received is called for every packet after the login, except for states of the session.
	Received func(session *Session, frame []byte)

	// Silent suppresses the response to a session request.
	Silent bool

	// PublicKey replaces the public key of the gateway.
	PublicKey []byte

	// RejectLogins simulates a changed password. It can be set at any time.
	RejectLogins atomic.Bool

	listener net.Listener

	mu       sync.Mutex
	statuses []byte
	sessions []*Session
}

// NewGateway creates a gateway, which has to be started with Start.
func NewGateway(t *testing.T) *Gateway {
	t.Helper()

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	return &Gateway{Address: listener.Addr().String(), listener: listener}
}

// Start accepts connections. The fields must not be changed afterwards.
func (gw *Gateway) Start() *Gateway {
	go func() {
		for {
			conn, err := gw.listener.Accept()
			if err != nil {
				return
			}

			go func() {
				defer func() { _ = conn.Close() }()

				_ = gw.serve(&Session{conn: conn})
			}()
		}
	}()

	return gw
}

// Statuses returns the states that clients have sent.
func (gw *Gateway) Statuses() []byte {
	gw.mu.Lock()
	defer gw.mu.Unlock()

	return bytes.Clone(gw.statuses)
}

// Sessions returns all sessions with a successful login.
func (gw *Gateway) Sessions() []*Session {
	gw.mu.Lock()
	defer gw.mu.Unlock()

	return append([]*Session(nil), gw.sessions...)
}

// Session is the connection of a client.
type Session struct {
	conn net.Conn
	key  *ipsecure.Cipher

	mu       sync.Mutex
	sequence uint64

	expected uint64
}

// Send encrypts the packet and sends it.
func (session *Session) Send(frame []byte) {
	session.SendRaw(session.Wrap(frame))
}

// SendRaw sends the packet as it is.
func (session *Session) SendRaw(frame []byte) {
	_, _ = session.conn.Write(frame)
}

// Close ends the connection.
func (session *Session) Close() {
	_ = session.conn.Close()
}

// Wrap encrypts the packet with the next sequence number.
func (session *Session) Wrap(frame []byte) []byte {
	session.mu.Lock()
	defer session.mu.Unlock()

	var nonce [ipsecure.NonceSize]byte

	binary.BigEndian.PutUint64(nonce[:], session.sequence<<16)
	copy(nonce[6:], []byte{0, 0x83, 1, 2, 3, 4})

	session.sequence++

	header := []byte{6, 0x10, 0x09, 0x50}
	header = binary.BigEndian.AppendUint16(header, uint16(38+len(frame)))
	header = binary.BigEndian.AppendUint16(header, sessionID)

	data, mac, err := session.key.Seal(nonce, header, frame)
	if err != nil {
		panic(err)
	}

	return append(append(append(header, nonce[:]...), data...), mac[:]...)
}

// unwrap decrypts a packet of the client.
func (session *Session) unwrap(frame []byte) ([]byte, error) {
	if len(frame) < 44 || frame[2] != 0x09 || frame[3] != 0x50 {
		return nil, errors.New("client sent a plain packet")
	}

	var (
		nonce [ipsecure.NonceSize]byte
		mac   [ipsecure.MACSize]byte
	)

	copy(nonce[:], frame[8:])
	copy(mac[:], frame[len(frame)-16:])

	if sequence := binary.BigEndian.Uint64(nonce[:]) >> 16; sequence != session.expected {
		return nil, errors.New("client sent a wrong sequence number")
	}

	session.expected++

	return session.key.Open(nonce, frame[:8], frame[22:len(frame)-16], mac)
}

func readFrame(conn net.Conn) ([]byte, error) {
	frame := make([]byte, 6)
	if _, err := io.ReadFull(conn, frame); err != nil {
		return nil, err
	}

	frame = append(frame, make([]byte, int(binary.BigEndian.Uint16(frame[4:]))-6)...)
	_, err := io.ReadFull(conn, frame[6:])

	return frame, err
}

func cipherFor(key []byte, err error) *ipsecure.Cipher {
	if err != nil {
		panic(err)
	}

	c, err := ipsecure.NewCipher(key)
	if err != nil {
		panic(err)
	}

	return c
}

func (gw *Gateway) serve(session *Session) error {
	request, err := readFrame(session.conn)
	if err != nil {
		return err
	}

	if !bytes.Equal(request[:14], []byte{6, 0x10, 0x09, 0x51, 0, 46, 8, 2, 0, 0, 0, 0, 0, 0}) {
		return errors.New("invalid session request")
	}

	if gw.Silent {
		_, err = readFrame(session.conn)
		return err
	}

	private, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}

	clientKey, err := ecdh.X25519().NewPublicKey(request[14:])
	if err != nil {
		return err
	}

	shared, err := private.ECDH(clientKey)
	if err != nil {
		return err
	}

	public := private.PublicKey().Bytes()
	if gw.PublicKey != nil {
		public = gw.PublicKey
	}

	xor := make([]byte, 32)
	for i := range xor {
		xor[i] = public[i] ^ request[14+i]
	}

	head := []byte{6, 0x10, 0x09, 0x52, 0, 56, sessionID >> 8, sessionID & 0xff}

	_, mac, err := cipherFor(ipsecure.DeviceKey(DeviceCode)).Seal(
		[ipsecure.NonceSize]byte{}, append(bytes.Clone(head), xor...), nil)
	if err != nil {
		return err
	}

	session.key = cipherFor(ipsecure.SessionKey(shared), nil)
	session.SendRaw(append(append(head, public...), mac[:]...))

	if err := gw.authenticate(session, xor); err != nil {
		return err
	}

	gw.mu.Lock()
	gw.sessions = append(gw.sessions, session)
	gw.mu.Unlock()

	return gw.receive(session)
}

func (gw *Gateway) authenticate(session *Session, xor []byte) error {
	frame, err := readFrame(session.conn)
	if err != nil {
		return err
	}

	auth, err := session.unwrap(frame)
	if err != nil {
		return err
	}

	_, mac, err := cipherFor(ipsecure.UserKey(Password)).Seal(
		[ipsecure.NonceSize]byte{}, append([]byte{6, 0x10, 0x09, 0x53, 0, 24, 0, UserID}, xor...), nil)
	if err != nil {
		return err
	}

	want := append([]byte{6, 0x10, 0x09, 0x53, 0, 24, 0, UserID}, mac[:]...)
	if gw.RejectLogins.Load() || !bytes.Equal(auth, want) {
		session.Send(Status(1))
		return errors.New("authentication failed")
	}

	session.Send(Status(0))

	return nil
}

func (gw *Gateway) receive(session *Session) error {
	for {
		frame, err := readFrame(session.conn)
		if err != nil {
			return err
		}

		payload, err := session.unwrap(frame)
		if err != nil {
			return err
		}

		if payload[2] == 0x09 && payload[3] == 0x54 {
			gw.mu.Lock()
			gw.statuses = append(gw.statuses, payload[6])
			gw.mu.Unlock()
		} else if gw.Received != nil {
			gw.Received(session, payload)
		}
	}
}

// Status returns the packet for a state of the session.
func Status(code byte) []byte {
	return []byte{6, 0x10, 0x09, 0x54, 0, 8, code, 0}
}
