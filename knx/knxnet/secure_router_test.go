// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/internal/ipsecure"
)

var testBackboneKey = []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}

// 03_08_09 KNX IP Secure v01.01.02 AS.pdf
// A.5.3 and A.6.2
const (
	testRoutingWrapper = "06100950003700" + "00c0c1c2c3c4c500fa12345678affe" +
		"b7ee7e8a1c2f7bbabec775fd6e10d0bc4b" + "7212a03aaae49da85689774c1d2b4da4"
	testTimerNotify = "061009550024" + "c0c1c2c3c4c500fa12345678affe" + "ee7b9b3083deb1570eb38d073adad985"
)

const testGroupTime = 0xc0c1c2c3c4c5

func testUnpack(t *testing.T, frame string) Service {
	t.Helper()

	data, err := hex.DecodeString(frame)
	if err != nil {
		t.Fatal(err)
	}

	var srv Service
	if _, err := Unpack(data, &srv); err != nil {
		t.Fatal(err)
	}

	return srv
}

func testRoutingInd() *RoutingInd {
	return &RoutingInd{Payload: &cemi.LDataInd{
		Control1: 0xbc, Control2: 0xd0, Source: 0x1159, Destination: 0x0ade,
		Data: &cemi.AppData{Command: cemi.GroupValueWrite, Data: []byte{1}},
	}}
}

func TestSecureRouting_Specification(t *testing.T) {
	key, err := ipsecure.NewCipher(testBackboneKey)
	if err != nil {
		t.Fatal(err)
	}

	serial := [6]byte{0x00, 0xfa, 0x12, 0x34, 0x56, 0x78}

	wrapper := &SecureWrapper{Sequence: testGroupTime, SerialNumber: serial, Tag: 0xaffe}
	if err := wrapper.seal(key, AllocAndPack(testRoutingInd())); err != nil {
		t.Fatal(err)
	}

	if got := hex.EncodeToString(AllocAndPack(wrapper)); got != testRoutingWrapper {
		t.Errorf("got wrapper %s", got)
	}

	notify := &TimerNotify{Time: testGroupTime, SerialNumber: serial, Tag: 0xaffe}
	if err := notify.seal(key); err != nil {
		t.Fatal(err)
	}

	if got := hex.EncodeToString(AllocAndPack(notify)); got != testTimerNotify {
		t.Errorf("got notification %s", got)
	}

	if err := testUnpack(t, testTimerNotify).(*TimerNotify).verify(key); err != nil {
		t.Error(err)
	}

	for bit := range timerNotifySize * 8 {
		frame, _ := hex.DecodeString(testTimerNotify)
		frame[headerSize+bit/8] ^= 1 << (bit % 8)

		if err := testUnpack(t, hex.EncodeToString(frame)).(*TimerNotify).verify(key); err == nil {
			t.Errorf("change of bit %d not noticed", bit)
		}
	}
}

// testGroup connects sockets like a multicast group. It records all packets.
type testGroup struct {
	mu      sync.Mutex
	members []*testMember
	packets []Service
}

type testMember struct {
	group  *testGroup
	queue  chan Service
	closed bool // protected by the mutex of the group
}

func (group *testGroup) join() *testMember {
	group.mu.Lock()
	defer group.mu.Unlock()

	member := &testMember{group: group, queue: make(chan Service, 100)}
	group.members = append(group.members, member)

	return member
}

func (member *testMember) Send(payload ServicePackable) error {
	var srv Service
	if _, err := Unpack(AllocAndPack(payload), &srv); err != nil {
		return err
	}

	member.group.mu.Lock()
	defer member.group.mu.Unlock()

	member.group.packets = append(member.group.packets, srv)

	for _, other := range member.group.members {
		if other != member && !other.closed {
			other.queue <- srv
		}
	}

	return nil
}

func (member *testMember) Inbound() <-chan Service { return member.queue }
func (member *testMember) LocalAddr() net.Addr     { return &net.UDPAddr{} }

func (member *testMember) Close() error {
	member.group.mu.Lock()
	defer member.group.mu.Unlock()

	if !member.closed {
		member.closed = true
		close(member.queue)
	}

	return nil
}

func (group *testGroup) recorded() []Service {
	group.mu.Lock()
	defer group.mu.Unlock()

	return append([]Service(nil), group.packets...)
}

func (group *testGroup) listen(t *testing.T, config SecureRouterConfig) *SecureRouterSocket {
	t.Helper()

	secure, err := newSecureRouterSocket(config)
	if err != nil {
		t.Fatal(err)
	}

	if err := secure.start(group.join()); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = secure.Close() })

	return secure
}

func testRouterConfig(initial uint64) SecureRouterConfig {
	return SecureRouterConfig{BackboneKey: testBackboneKey, Latency: 500 * time.Millisecond, InitialTime: initial}
}

func expectRouting(t *testing.T, sock Socket, want bool) {
	t.Helper()

	timeout := 10 * time.Second
	if !want {
		timeout = 50 * time.Millisecond
	}

	select {
	case msg := <-sock.Inbound():
		if _, ok := msg.(*RoutingInd); !ok || !want {
			t.Errorf("got message %T", msg)
		}
	case <-time.After(timeout):
		if want {
			t.Error("got no message")
		}
	}
}

func TestSecureRouterSocket(t *testing.T) {
	group := &testGroup{}

	// Nobody answers the first device.
	start := time.Now()
	first := group.listen(t, testRouterConfig(1000000))

	if waited := time.Since(start); waited < time.Second {
		t.Errorf("waited only for %v", waited)
	}

	// The second one adopts the time of the first.
	start = time.Now()
	second := group.listen(t, testRouterConfig(0))

	if waited := time.Since(start); waited > 1500*time.Millisecond {
		t.Errorf("synchronizing took %v", waited)
	}

	if a, b := first.Time(), second.Time(); b < 1000000 || a > b+50 || b > a+50 {
		t.Errorf("got times %d and %d", a, b)
	}

	for _, pair := range [][2]*SecureRouterSocket{{first, second}, {second, first}} {
		for range 3 {
			if err := pair[0].Send(testRoutingInd()); err != nil {
				t.Fatal(err)
			}

			expectRouting(t, pair[1], true)
		}
	}

	// No packet may have the same nonce or be readable.
	seen := make(map[string]bool)

	for _, msg := range group.recorded() {
		switch msg := msg.(type) {
		case *TimerNotify:
		case *SecureWrapper:
			key := fmt.Sprint(msg.Sequence, msg.SerialNumber)
			if seen[key] || bytes.Contains(msg.Data, []byte{0x11, 0x59, 0x0a, 0xde}) || msg.SessionID != 0 {
				t.Errorf("unexpected packet %+v", msg)
			}

			seen[key] = true
		default:
			t.Errorf("%T has been sent without encryption", msg)
		}
	}
}

func TestSecureRouterSocket_Discarded(t *testing.T) {
	group := &testGroup{}
	secure := group.listen(t, testRouterConfig(1000000))
	attacker := group.join()
	other, _ := ipsecure.NewCipher(make([]byte, 16))

	wrap := func(age uint64, key *ipsecure.Cipher, payload ServicePackable, session uint16) *SecureWrapper {
		wrapper := &SecureWrapper{Sequence: secure.Time() - age, SerialNumber: [6]byte{9}, Tag: 9, SessionID: session}
		if err := wrapper.seal(key, AllocAndPack(payload)); err != nil {
			t.Fatal(err)
		}

		return wrapper
	}

	before := secure.Time()

	for name, packet := range map[string]ServicePackable{
		"plain":      testRoutingInd(),
		"plain busy": &RoutingBusy{WaitTime: time.Second},
		"wrong key":  wrap(0, other, testRoutingInd(), 0),
		"session":    wrap(0, secure.key, testRoutingInd(), 1),
		"service":    wrap(0, secure.key, &SessionStatus{}, 0),
		"nested":     wrap(0, secure.key, wrap(0, secure.key, testRoutingInd(), 0), 0),
		"forged":     &TimerNotify{Time: 1 << 47},
		"future":     &SecureWrapper{Sequence: 1 << 47, Data: make([]byte, 20)},
	} {
		if err := attacker.Send(packet); err != nil {
			t.Fatal(name, err)
		}
	}

	expectRouting(t, secure, false)

	if secure.Time() > before+10000 {
		t.Error("the time has been changed by a forged packet")
	}

	if err := attacker.Send(wrap(0, secure.key, testRoutingInd(), 0)); err != nil {
		t.Fatal(err)
	}

	expectRouting(t, secure, true)

	// An old packet is answered, so that its sender can correct its time.
	if err := attacker.Send(wrap(2000, secure.key, testRoutingInd(), 0)); err != nil {
		t.Fatal(err)
	}

	expectRouting(t, secure, false)

	deadline := time.After(10 * time.Second)

	for {
		select {
		case msg := <-attacker.Inbound():
			notify, ok := msg.(*TimerNotify)
			if !ok {
				continue
			}

			if notify.SerialNumber != [6]byte{9} || notify.Tag != 9 || notify.Time < before {
				continue
			}

			if err := notify.verify(secure.key); err != nil {
				t.Error(err)
			}

			return
		case <-deadline:
			t.Fatal("there is no answer to an outdated packet")
		}
	}
}

// Before the time is certain, recorded packets could be sent again.
func TestSecureRouterSocket_NotSynchronized(t *testing.T) {
	group := &testGroup{}
	attacker := group.join()

	secure, err := newSecureRouterSocket(testRouterConfig(0))
	if err != nil {
		t.Fatal(err)
	}

	replay := testUnpack(t, testRoutingWrapper).(*SecureWrapper)
	member := group.join()

	if err := attacker.Send(replay); err != nil {
		t.Fatal(err)
	}

	if err := secure.start(member); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = secure.Close() })
	expectRouting(t, secure, false)

	// The recorded time is a lower limit, so the same packet is outdated now.
	if secure.Time() < testGroupTime {
		t.Errorf("got time %d", secure.Time())
	}

	if err := attacker.Send(replay); err != nil {
		t.Fatal(err)
	}

	expectRouting(t, secure, false)
}

func TestSecureRouterSocket_Close(t *testing.T) {
	secure := (&testGroup{}).listen(t, testRouterConfig(0))

	if err := secure.Close(); err != nil {
		t.Error(err)
	}

	select {
	case _, open := <-secure.Inbound():
		if open {
			t.Error("got a message")
		}
	case <-time.After(5 * time.Second):
		t.Error("inbound channel is not closed")
	}
}

func TestSecureRouterConfig(t *testing.T) {
	for name, config := range map[string]SecureRouterConfig{
		"no key":       {},
		"short key":    {BackboneKey: make([]byte, 15)},
		"low latency":  {BackboneKey: testBackboneKey, Latency: time.Millisecond},
		"high latency": {BackboneKey: testBackboneKey, Latency: 2 * time.Minute},
		"time":         {BackboneKey: testBackboneKey, InitialTime: 1 << 48},
	} {
		if _, err := ListenRouterSecure(nil, "224.0.23.12:3671", false, config); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}

	secure, err := newSecureRouterSocket(SecureRouterConfig{BackboneKey: testBackboneKey})
	if err != nil || secure.timer.latency != 2000 || secure.timer.syncLatency != 200 {
		t.Errorf("got %v, %v", secure, err)
	}

	config := testRouterConfig(0)
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if text := fmt.Sprintf(format, config); strings.Contains(text, "1 2 3") || strings.Contains(text, "0x1, 0x2") {
			t.Errorf("%s reveals the key: %s", format, text)
		}
	}
}

// Only the answer to our own notification proves that the time is current.
func TestSecureRouterSocket_Challenge(t *testing.T) {
	for name, test := range map[string]struct {
		time   uint64
		serial byte
		tag    uint16
		synced bool
	}{
		"answer":       {5000000, 0, 7, true},
		"other tag":    {5000000, 0, 8, false},
		"other device": {5000000, 1, 7, false},
		"own echo":     {1000000, 0, 7, false},
	} {
		secure, err := newSecureRouterSocket(testRouterConfig(1000000))
		if err != nil {
			t.Fatal(err)
		}

		tag := uint16(7)
		secure.challenge = &tag

		notify := &TimerNotify{Time: test.time, SerialNumber: secure.serialNumber, Tag: test.tag}
		notify.SerialNumber[0] = test.serial

		if err := notify.seal(secure.key); err != nil {
			t.Fatal(err)
		}

		if err := secure.handleNotify(notify); err != nil {
			t.Fatal(err)
		}

		if synced := secure.challenge == nil; synced != test.synced || secure.Time() < test.time {
			t.Errorf("%s: synchronized is %v, time %d", name, synced, secure.Time())
		}
	}
}
