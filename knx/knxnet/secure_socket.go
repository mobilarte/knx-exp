// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/mobilarte/knx-exp/knx/internal/ipsecure"
	"github.com/mobilarte/knx-exp/knx/util"
)

const (
	// Time to wait for each response of the gateway while creating the session.
	// 2.2.3.6.1 and 2.2.3.8.1
	sessionResponseTimeout = 10 * time.Second

	// Gateways end a session after 60 seconds without a packet from the client. ETS 6 and xknx use the
	// same interval.
	// 2.2.3.5.2.1.1 timeoutSession
	sessionKeepaliveInterval = 15 * time.Second

	// Time for telling the gateway that the session ends.
	sessionCloseTimeout = 500 * time.Millisecond

	// Highest sequence number, as it has 48 bits.
	maxSequence = 1<<48 - 1

	// Highest user ID. 0 and everything above are reserved.
	maxUserID = 0x7f
)

// clientSerialNumber is sent in place of a KNX serial number, which only devices have. Both sides encrypt
// with the same key and count from 0, so it must differ from the one of the gateway. It therefore must
// not be 0, which other software might use.
var clientSerialNumber = [6]byte{0, 0, 'k', 'n', 'x', 'e'}

// ErrDeviceAuthentication is returned if the gateway does not know its authentication code. Either the
// configured code is wrong, or it is another device that pretends to be the gateway.
var ErrDeviceAuthentication = errors.New(
	"gateway could not be verified, the device authentication code does not match")

// SecureConfig contains the credentials for KNX IP Secure. They are part of the ETS project.
type SecureConfig struct {
	// UserID selects the user, which decides what tunnels can be used. ETS usually assigns 2 to the first
	// tunnel, 3 to the second and so on. User 1 is for the management of the gateway.
	UserID uint8

	// Password is the password of the user, which ETS shows as the password of the tunnel.
	Password string

	// DeviceAuthenticationCode allows verifying that the gateway is genuine. ETS shows it in the settings
	// of the gateway. It is not the factory key (FDSK) on the label.
	DeviceAuthenticationCode string

	// SkipDeviceAuthentication accepts every gateway. An attacker in the network can then pretend to be
	// the gateway, read and change all telegrams, and try to guess the password. It must be set if there
	// is no DeviceAuthenticationCode.
	SkipDeviceAuthentication bool
}

// String does not reveal the credentials, so that they do not end up in a log.
func (config SecureConfig) String() string {
	return fmt.Sprintf("{UserID:%d, credentials hidden}", config.UserID)
}

// GoString does not reveal the credentials, so that they do not end up in a log.
func (config SecureConfig) GoString() string {
	return "knxnet.SecureConfig" + config.String()
}

// secureKeys are the keys that belong to a SecureConfig. The one of the device is nil if it is not verified.
type secureKeys struct {
	user, device *ipsecure.Cipher
}

func (config SecureConfig) keys() (keys secureKeys, err error) {
	if config.UserID == 0 || config.UserID > maxUserID {
		return keys, fmt.Errorf("user ID %d is not between 1 and %d", config.UserID, maxUserID)
	}

	if config.DeviceAuthenticationCode == "" && !config.SkipDeviceAuthentication {
		return keys, errors.New("device authentication code is missing")
	}

	keys.user, err = newCipher(ipsecure.UserKey(config.Password))
	if err != nil || config.SkipDeviceAuthentication {
		return keys, err
	}

	keys.device, err = newCipher(ipsecure.DeviceKey(config.DeviceAuthenticationCode))

	return keys, err
}

func newCipher(key []byte, err error) (*ipsecure.Cipher, error) {
	if err != nil {
		return nil, err
	}

	return ipsecure.NewCipher(key)
}

// SecureSocket is a TCP socket that encrypts all packets with KNX IP Secure. Packets from the gateway which
// are not encrypted, or whose encryption is not valid, are discarded.
type SecureSocket struct {
	sock      *TunnelSocket
	key       *ipsecure.Cipher
	sessionID uint16

	inbound chan Service
	closer  *closer

	// Lowest sequence number that the next packet may have. Only used by the receiver.
	expected uint64

	// Packets must be sent in the order of their sequence numbers.
	sendMu    sync.Mutex
	sequence  uint64
	keepalive *time.Timer
	interval  time.Duration
}

// DialTunnelSecure creates a new Socket which can used to exchange encrypted KNXnet/IP packets with a single
// gateway through TCP. It returns ErrDeviceAuthentication if the gateway cannot be verified, and
// SessionAuthenticationFailed if the gateway rejects the user.
func DialTunnelSecure(ctx context.Context, address string, config SecureConfig) (*SecureSocket, error) {
	return dialTunnelSecure(ctx, address, config, sessionKeepaliveInterval)
}

func dialTunnelSecure(
	ctx context.Context, address string, config SecureConfig, interval time.Duration,
) (*SecureSocket, error) {
	keys, err := config.keys()
	if err != nil {
		return nil, err
	}

	sock, err := dialTunnelTCP(ctx, address)
	if err != nil {
		return nil, err
	}

	secure := &SecureSocket{
		sock:     sock,
		inbound:  make(chan Service),
		closer:   newCloser(),
		interval: interval,
	}

	if err := secure.login(ctx, config.UserID, keys); err != nil {
		_ = sock.Close()
		return nil, err
	}

	secure.sendMu.Lock()
	secure.keepalive = time.AfterFunc(interval, secure.sendKeepalive)
	secure.sendMu.Unlock()

	go secure.serve()

	return secure, nil
}

// Send encrypts and transmits a KNXnet/IP packet.
func (secure *SecureSocket) Send(payload ServicePackable) error {
	secure.sendMu.Lock()
	defer secure.sendMu.Unlock()

	return secure.sendLocked(payload)
}

// Inbound provides a channel from which you can retrieve incoming packets, after they have been decrypted. It
// is closed when the connection or the session ends.
func (secure *SecureSocket) Inbound() <-chan Service {
	return secure.inbound
}

// Close ends the session and shuts the socket down.
func (secure *SecureSocket) Close() error {
	secure.closer.close()

	// This also aborts a Send that blocks because the gateway has vanished.
	_ = secure.sock.conn.SetWriteDeadline(time.Now().Add(sessionCloseTimeout))

	// The end of the TCP connection also ends the session, so this is not essential.
	if secure.sendMu.TryLock() {
		secure.keepalive.Stop()

		_ = secure.sendLocked(&SessionStatus{Status: SessionClosed})
		secure.sendMu.Unlock()
	}

	return secure.sock.Close()
}

// LocalAddr returns the local address.
func (secure *SecureSocket) LocalAddr() net.Addr {
	return secure.sock.LocalAddr()
}

// sendLocked encrypts and transmits a packet. The caller must hold sendMu.
func (secure *SecureSocket) sendLocked(payload ServicePackable) error {
	if secure.sequence > maxSequence {
		return errors.New("secure session has no more sequence numbers")
	}

	wrapper := &SecureWrapper{
		SessionID:    secure.sessionID,
		Sequence:     secure.sequence,
		SerialNumber: clientSerialNumber,
	}

	if err := wrapper.seal(secure.key, AllocAndPack(payload)); err != nil {
		return err
	}

	// The number must never be used again, even if sending fails.
	secure.sequence++

	if err := secure.sock.Send(wrapper); err != nil {
		return err
	}

	if secure.keepalive != nil {
		secure.keepalive.Reset(secure.interval)
	}

	return nil
}

// sendKeepalive prevents the gateway from ending the session. Sending starts the timer again.
func (secure *SecureSocket) sendKeepalive() {
	select {
	case <-secure.closer.done:
		return
	default:
	}

	if err := secure.Send(&SessionStatus{Status: SessionKeepalive}); err != nil {
		util.Log(secure.sock.conn, "Error while sending session keepalive: %v", err)
	}
}

// login creates the session.
// 2.4.1 Secure session setup
func (secure *SecureSocket) login(ctx context.Context, userID uint8, keys secureKeys) error {
	// Every session needs its own key pair.
	private, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}

	req := &SessionReq{Control: HostInfo{Protocol: TCP4}}
	copy(req.PublicKey[:], private.PublicKey().Bytes())

	if err := secure.sock.Send(req); err != nil {
		return err
	}

	res, err := waitSession(ctx, secure.sock, func(msg Service) (*SessionRes, bool) {
		res, ok := msg.(*SessionRes)
		return res, ok
	})
	if err != nil {
		return fmt.Errorf("requesting a secure session: %w", err)
	}

	if err := secure.exchangeKeys(private, req, res, keys); err != nil {
		return err
	}

	auth := &SessionAuth{UserID: userID}

	_, auth.MAC, err = keys.user.Seal([ipsecure.NonceSize]byte{}, auth.additional(req.PublicKey, res.PublicKey), nil)
	if err != nil {
		return err
	}

	if err := secure.Send(auth); err != nil {
		return err
	}

	status, err := waitSession(ctx, secure.sock, func(msg Service) (*SessionStatus, bool) {
		payload, err := secure.open(msg)
		if err != nil {
			util.Log(secure.sock.conn, "Discarding packet during authentication: %v", err)
			return nil, false
		}

		status, ok := payload.(*SessionStatus)

		return status, ok
	})
	if err != nil {
		return fmt.Errorf("authenticating the secure session: %w", err)
	}

	if status.Status != SessionAuthenticated {
		return status.Status
	}

	return nil
}

// exchangeKeys verifies the gateway and calculates the key of the session.
func (secure *SecureSocket) exchangeKeys(
	private *ecdh.PrivateKey, req *SessionReq, res *SessionRes, keys secureKeys,
) error {
	if keys.device != nil {
		_, err := keys.device.Open([ipsecure.NonceSize]byte{}, res.additional(req.PublicKey), nil, res.MAC)
		if err != nil {
			return ErrDeviceAuthentication
		}
	}

	// This identifier is reserved for multicast.
	if res.SessionID == 0 {
		return errors.New("gateway sent an invalid secure session")
	}

	public, err := ecdh.X25519().NewPublicKey(res.PublicKey[:])
	if err != nil {
		return err
	}

	// Fails if the public key would lead to a predictable result.
	shared, err := private.ECDH(public)
	if err != nil {
		return err
	}

	secure.sessionID = res.SessionID
	secure.key, err = ipsecure.NewCipher(ipsecure.SessionKey(shared))

	return err
}

// waitSession waits for a message that is accepted. Others are ignored.
func waitSession[T Service](ctx context.Context, sock *TunnelSocket, accept func(msg Service) (T, bool)) (T, error) {
	var none T

	ctx, cancel := context.WithTimeout(ctx, sessionResponseTimeout)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			return none, ctx.Err()

		case msg, open := <-sock.Inbound():
			if !open {
				return none, errors.New("gateway closed the connection")
			}

			if res, ok := accept(msg); ok {
				return res, nil
			}
		}
	}
}

// open verifies and decrypts a received packet.
// 2.2.1.3.3 Reception and decoding
func (secure *SecureSocket) open(msg Service) (Service, error) {
	wrapper, ok := msg.(*SecureWrapper)
	if !ok {
		return nil, fmt.Errorf("service %v is not encrypted", msg.Service())
	}

	if wrapper.SessionID != secure.sessionID {
		return nil, fmt.Errorf("packet is for session %d instead of %d", wrapper.SessionID, secure.sessionID)
	}

	if wrapper.Sequence < secure.expected {
		return nil, fmt.Errorf("sequence number %d is outdated", wrapper.Sequence)
	}

	frame, err := wrapper.open(secure.key)
	if err != nil {
		return nil, err
	}

	// Only now it is certain that the sequence number is from the gateway.
	secure.expected = wrapper.Sequence + 1

	var payload Service

	if _, err := Unpack(frame, &payload); err != nil {
		return nil, err
	}

	// Sessions cannot be nested.
	// 2.2.3.5.1 Associating session keys to secure sessions
	switch payload.(type) {
	case *SecureWrapper, *SessionReq, *SessionRes, *SessionAuth:
		return nil, fmt.Errorf("service %v is not allowed within a session", payload.Service())
	}

	return payload, nil
}

// serve is the receiver worker.
func (secure *SecureSocket) serve() {
	// A closed inbound channel indicates to its readers that the worker has terminated.
	defer close(secure.inbound)

	for msg := range secure.sock.Inbound() {
		payload, err := secure.open(msg)
		if err != nil {
			util.Log(secure.sock.conn, "Discarding packet: %v", err)
			continue
		}

		if status, ok := payload.(*SessionStatus); ok {
			if status.Status == SessionKeepalive || status.Status == SessionAuthenticated {
				continue
			}

			util.Log(secure.sock.conn, "Gateway ended the secure session: %v", status.Status)

			return
		}

		if !deliver(secure.inbound, secure.closer.done, payload) {
			return
		}
	}
}
