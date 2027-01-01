// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	mathrand "math/rand/v2"
	"net"
	"sync"
	"time"

	"github.com/mobilarte/knx-exp/knx/internal/ipsecure"
	"github.com/mobilarte/knx-exp/knx/util"
)

// DefaultLatency is used if SecureRouterConfig.Latency is 0.
// 03_08_09 KNX IP Secure v01.01.02 AS.pdf
// 2.2.2.3.2.2 Parameters, latencyTolerance
const DefaultLatency = 2 * time.Second

// Limits for SecureRouterConfig.Latency. Shorter than a millisecond cannot be measured.
const (
	minLatency = 10 * time.Millisecond
	maxLatency = 65535 * time.Millisecond
)

// SecureRouterConfig contains the settings for secure routing. They are part of the ETS project and must be
// the same for all devices of the multicast group.
type SecureRouterConfig struct {
	// BackboneKey encrypts all packets. It has 16 bytes.
	BackboneKey []byte

	// Latency is the maximum age of a packet. Older ones are discarded, as they may have been recorded and
	// sent again. 0 selects DefaultLatency.
	Latency time.Duration

	// InitialTime is the lowest time of the group to start with, in milliseconds. All devices of a group share
	// a time that only increases. It is determined at the beginning, so this only matters if no other device
	// answers. Somebody could then send recorded packets. Use the last SecureRouterSocket.Time, if it has
	// been stored.
	InitialTime uint64
}

// String does not reveal the key, so that it does not end up in a log.
func (config SecureRouterConfig) String() string {
	return fmt.Sprintf("{BackboneKey:hidden Latency:%v InitialTime:%d}", config.Latency, config.InitialTime)
}

// GoString does not reveal the key, so that it does not end up in a log.
func (config SecureRouterConfig) GoString() string {
	return "knxnet.SecureRouterConfig" + config.String()
}

// SecureRouterSocket is a multicast socket that encrypts all packets with KNX IP Secure. Packets which are
// not encrypted, outdated, or whose encryption is not valid, are discarded.
type SecureRouterSocket struct {
	sock Socket
	key  *ipsecure.Cipher

	// Takes the place of a KNX serial number, which only devices have. All members of the group encrypt with
	// the same key, so it must be unique.
	serialNumber [6]byte

	inbound chan Service
	closer  *closer
	started time.Time

	// Protects the timer, and keeps the packets in the order of their time.
	mu     sync.Mutex
	timer  groupTimer
	notify *time.Timer

	// Tag of the first notification. It is nil as soon as the time of the group is certain.
	challenge *uint16
	synced    chan struct{}
}

// ListenRouterSecure creates a new Socket which can be used to exchange encrypted KNXnet/IP packets with a
// multicast group, see ListenRouterOnInterface.
//
// It first asks the other devices for the time of the group. If none of them answers, this takes a bit more
// than 3 times the latency. There is no error in this case, as the other devices may be turned off. A wrong
// key has the same effect.
func ListenRouterSecure(ifi *net.Interface, multicastAddress string, multicastLoopbackEnabled bool,
	config SecureRouterConfig) (*SecureRouterSocket, error) {
	secure, err := newSecureRouterSocket(config)
	if err != nil {
		return nil, err
	}

	sock, err := ListenRouterOnInterface(ifi, multicastAddress, multicastLoopbackEnabled)
	if err != nil {
		return nil, err
	}

	if err := secure.start(sock); err != nil {
		_ = sock.Close()
		return nil, err
	}

	return secure, nil
}

func newSecureRouterSocket(config SecureRouterConfig) (*SecureRouterSocket, error) {
	key, err := ipsecure.NewCipher(config.BackboneKey)
	if err != nil {
		return nil, fmt.Errorf("backbone key: %w", err)
	}

	if config.Latency == 0 {
		config.Latency = DefaultLatency
	}

	if config.Latency < minLatency || config.Latency > maxLatency {
		return nil, fmt.Errorf("latency %v is not between %v and %v", config.Latency, minLatency, maxLatency)
	}

	if config.InitialTime > maxSequence {
		return nil, fmt.Errorf("initial time %d is too high", config.InitialTime)
	}

	secure := &SecureRouterSocket{
		key:     key,
		inbound: make(chan Service),
		closer:  newCloser(),
		started: time.Now(),
		timer: groupTimer{
			latency:     config.Latency.Milliseconds(),
			syncLatency: config.Latency.Milliseconds() / syncLatencyFraction,
			random:      func(low, high int64) int64 { return low + mathrand.Int64N(high-low+1) },
			offset:      int64(config.InitialTime),
			lastSent:    -1,
		},
		synced: make(chan struct{}),
	}

	// The first two bytes are the manufacturer, which is 0 for none.
	_, err = rand.Read(secure.serialNumber[2:])

	return secure, err
}

// Send encrypts and transmits a KNXnet/IP packet.
func (secure *SecureRouterSocket) Send(payload ServicePackable) error {
	secure.mu.Lock()
	defer secure.mu.Unlock()

	sequence := secure.timer.send(secure.now())
	secure.resetNotify()

	if sequence > maxSequence {
		return errors.New("time of the multicast group is too high")
	}

	wrapper := &SecureWrapper{Sequence: uint64(sequence), SerialNumber: secure.serialNumber, Tag: randomTag()}

	if err := wrapper.seal(secure.key, AllocAndPack(payload)); err != nil {
		return err
	}

	return secure.sock.Send(wrapper)
}

// Inbound provides a channel from which you can retrieve incoming packets, after they have been decrypted.
func (secure *SecureRouterSocket) Inbound() <-chan Service {
	return secure.inbound
}

// Time returns the current time of the multicast group in milliseconds, see SecureRouterConfig.InitialTime.
func (secure *SecureRouterSocket) Time() uint64 {
	secure.mu.Lock()
	defer secure.mu.Unlock()

	return uint64(secure.timer.value(secure.now()))
}

// Close shuts the socket down. This will indirectly terminate the associated workers.
func (secure *SecureRouterSocket) Close() error {
	secure.closer.close()

	secure.mu.Lock()
	secure.notify.Stop()
	secure.mu.Unlock()

	return secure.sock.Close()
}

// LocalAddr returns the local UDP address.
func (secure *SecureRouterSocket) LocalAddr() net.Addr {
	return secure.sock.LocalAddr()
}

// start determines the time of the group and then starts the worker for notifications.
// 2.2.2.3.2.8 Starting the multicast timer synchronization
func (secure *SecureRouterSocket) start(sock Socket) error {
	secure.sock = sock

	secure.mu.Lock()

	tag := randomTag()
	secure.challenge = &tag

	// Calling Send is only possible after the time is known.
	secure.notify = time.AfterFunc(time.Hour, secure.notifyExpired)
	secure.notify.Stop()

	// Another device answers if our time is outdated, or else it is correct. The answer comes after this time
	// at the latest.
	_, answer := secure.timer.updateDelay()
	wait := time.Duration(answer+2*secure.timer.latency) * time.Millisecond

	err := secure.sendNotify(notifyOrigin{secure.serialNumber, tag})
	secure.mu.Unlock()

	if err != nil {
		return err
	}

	go secure.serve()

	answered := true

	select {
	case <-secure.synced:
	case <-time.After(wait):
		answered = false
	}

	secure.mu.Lock()
	defer secure.mu.Unlock()

	if !answered && secure.challenge != nil {
		util.Log(secure, "No device has confirmed the time of the multicast group")

		secure.challenge = nil
	}

	secure.timer.schedulePeriodic(secure.now())
	secure.resetNotify()

	return nil
}

func (secure *SecureRouterSocket) now() int64 {
	return time.Since(secure.started).Milliseconds()
}

// resetNotify adopts the deadline of the timer. The caller must hold mu.
func (secure *SecureRouterSocket) resetNotify() {
	select {
	case <-secure.closer.done:
		return
	default:
	}

	if secure.challenge == nil {
		secure.notify.Reset(time.Duration(secure.timer.deadline-secure.now()) * time.Millisecond)
	}
}

// notifyExpired sends a notification at the deadline.
func (secure *SecureRouterSocket) notifyExpired() {
	secure.mu.Lock()
	defer secure.mu.Unlock()

	// The deadline may have changed in the meantime.
	if now := secure.now(); now >= secure.timer.deadline {
		origin := secure.timer.expired(now)
		if origin == nil {
			origin = &notifyOrigin{secure.serialNumber, randomTag()}
		}

		select {
		case <-secure.closer.done:
			return
		default:
		}

		if err := secure.sendNotify(*origin); err != nil {
			util.Log(secure, "Error while sending timer notification: %v", err)
		}
	}

	secure.resetNotify()
}

// sendNotify tells the other devices the time of the group. The caller must hold mu.
func (secure *SecureRouterSocket) sendNotify(origin notifyOrigin) error {
	value := secure.timer.value(secure.now())
	if value > maxSequence {
		return errors.New("time of the multicast group is too high")
	}

	notify := &TimerNotify{Time: uint64(value), SerialNumber: origin.serialNumber, Tag: origin.tag}
	if err := notify.seal(secure.key); err != nil {
		return err
	}

	return secure.sock.Send(notify)
}

// serve is the receiver worker.
func (secure *SecureRouterSocket) serve() {
	// A closed inbound channel indicates to its readers that the worker has terminated.
	defer close(secure.inbound)

	for msg := range secure.sock.Inbound() {
		payload, err := secure.open(msg)
		if err != nil {
			util.Log(secure, "Discarding packet: %v", err)
			continue
		}

		if payload != nil && !deliver(secure.inbound, secure.closer.done, payload) {
			return
		}
	}
}

// open verifies and decrypts a received packet. It returns nil if there is nothing to deliver.
// 2.2.1.3.3 Reception and decoding
func (secure *SecureRouterSocket) open(msg Service) (Service, error) {
	switch msg := msg.(type) {
	case *TimerNotify:
		return nil, secure.handleNotify(msg)
	case *SecureWrapper:
		return secure.openWrapper(msg)
	default:
		return nil, fmt.Errorf("service %v is not encrypted", msg.Service())
	}
}

func (secure *SecureRouterSocket) openWrapper(wrapper *SecureWrapper) (Service, error) {
	if wrapper.SessionID != 0 {
		return nil, fmt.Errorf("packet is for session %d", wrapper.SessionID)
	}

	frame, err := wrapper.open(secure.key)
	if err != nil {
		return nil, err
	}

	if !secure.acceptTime(wrapper) {
		return nil, fmt.Errorf("time %d is outdated", wrapper.Sequence)
	}

	var payload Service

	if _, err := Unpack(frame, &payload); err != nil {
		return nil, err
	}

	// 2.2.1.4 Access Control
	switch payload.(type) {
	case *RoutingInd, *RoutingLost, *RoutingBusy:
		return payload, nil
	}

	return nil, fmt.Errorf("service %v is not allowed in a multicast group", payload.Service())
}

// acceptTime returns false if the packet must be discarded because of its age.
func (secure *SecureRouterSocket) acceptTime(wrapper *SecureWrapper) bool {
	secure.mu.Lock()
	defer secure.mu.Unlock()

	now := secure.now()

	// The packet may be a recorded one. Its time nevertheless is a lower limit.
	if secure.challenge != nil {
		secure.timer.advance(now, int64(wrapper.Sequence))
		return false
	}

	accepted := secure.timer.received(now, int64(wrapper.Sequence), notifyOrigin{wrapper.SerialNumber, wrapper.Tag})
	secure.resetNotify()

	return accepted
}

func (secure *SecureRouterSocket) handleNotify(notify *TimerNotify) error {
	if err := notify.verify(secure.key); err != nil {
		return err
	}

	secure.mu.Lock()
	defer secure.mu.Unlock()

	now := secure.now()
	received := int64(notify.Time)

	if secure.challenge != nil {
		// Our own notification may come back, but it does not contain a higher time.
		answer := notify.SerialNumber == secure.serialNumber && notify.Tag == *secure.challenge &&
			received > secure.timer.value(now)
		secure.timer.advance(now, received)

		if answer {
			secure.challenge = nil
			close(secure.synced)
		}

		return nil
	}

	secure.timer.notified(now, received, notifyOrigin{notify.SerialNumber, notify.Tag})
	secure.resetNotify()

	return nil
}

func randomTag() uint16 {
	return uint16(mathrand.Uint32())
}

const timerNotifySize = ipsecure.NonceSize + ipsecure.MACSize

// A TimerNotify tells the other devices of a multicast group the current time.
// 2.2.2.4 TIMER_NOTIFY
type TimerNotify struct {
	// Time of the group in milliseconds. Only 48 bits are used.
	Time uint64

	// KNX serial number of the sender, or of the outdated packet that is answered
	SerialNumber [6]byte

	// Random number, or the one of the outdated packet that is answered
	Tag uint16

	// Encrypted message authentication code
	MAC [ipsecure.MACSize]byte
}

// Service returns the service identifier for timer notifications.
func (TimerNotify) Service() ServiceID {
	return TimerNotifyService
}

// Size returns the packed size.
func (TimerNotify) Size() uint {
	return timerNotifySize
}

// Pack assembles the service payload in the given buffer.
func (notify *TimerNotify) Pack(buffer []byte) {
	nonce := notify.nonce()

	copy(buffer[copy(buffer, nonce[:]):], notify.MAC[:])
}

// Unpack parses the given service payload in order to initialize the structure.
func (notify *TimerNotify) Unpack(data []byte) (uint, error) {
	if len(data) != timerNotifySize {
		return 0, errSecureLength
	}

	notify.Time = uint64(binary.BigEndian.Uint16(data))<<32 | uint64(binary.BigEndian.Uint32(data[2:]))
	copy(notify.SerialNumber[:], data[6:])
	notify.Tag = binary.BigEndian.Uint16(data[12:])
	copy(notify.MAC[:], data[ipsecure.NonceSize:])

	return timerNotifySize, nil
}

// nonce returns the part of the packet which makes its encryption unique.
func (notify *TimerNotify) nonce() [ipsecure.NonceSize]byte {
	return (&SecureWrapper{Sequence: notify.Time, SerialNumber: notify.SerialNumber, Tag: notify.Tag}).nonce()
}

// seal calculates the message authentication code.
func (notify *TimerNotify) seal(key *ipsecure.Cipher) (err error) {
	_, notify.MAC, err = key.Seal(notify.nonce(), secureHeader(TimerNotifyService, timerNotifySize), nil)

	return err
}

// verify checks the message authentication code.
func (notify *TimerNotify) verify(key *ipsecure.Cipher) error {
	_, err := key.Open(notify.nonce(), secureHeader(TimerNotifyService, timerNotifySize), nil, notify.MAC)

	return err
}
