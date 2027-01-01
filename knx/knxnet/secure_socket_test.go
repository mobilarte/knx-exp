// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/internal/ipsecuretest"
	"github.com/mobilarte/knx-exp/knx/knxnet"
)

func testSecureConfig() knxnet.SecureConfig {
	return knxnet.SecureConfig{
		UserID: ipsecuretest.UserID, Password: ipsecuretest.Password,
		DeviceAuthenticationCode: ipsecuretest.DeviceCode,
	}
}

func dialSecure(t *testing.T, gw *ipsecuretest.Gateway) (*knxnet.SecureSocket, *ipsecuretest.Session) {
	t.Helper()

	sock, err := knxnet.DialTunnelSecure(t.Context(), gw.Address, testSecureConfig())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = sock.Close() })
	waitFor(t, "session", func() bool { return len(gw.Sessions()) > 0 })

	return sock, gw.Sessions()[0]
}

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); !condition(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("Timeout while waiting for: %s", what)
		}
	}
}

// discState returns a packet that can be recognised by its channel.
func discState(channel byte) []byte {
	return knxnet.AllocAndPack(&knxnet.DiscRes{Channel: channel})
}

func expectChannel(t *testing.T, sock *knxnet.SecureSocket, want uint8) {
	t.Helper()

	select {
	case msg := <-sock.Inbound():
		if res, ok := msg.(*knxnet.DiscRes); !ok || res.Channel != want {
			t.Errorf("Got %T %+v, want channel %d", msg, msg, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("Packet with channel %d did not arrive", want)
	}
}

func TestSecureSocket_Exchange(t *testing.T) {
	gw := ipsecuretest.NewGateway(t)
	gw.Received = func(session *ipsecuretest.Session, frame []byte) { session.Send(frame) }
	sock, _ := dialSecure(t, gw.Start())

	for i := range uint8(5) {
		if err := sock.Send(&knxnet.DiscRes{Channel: i}); err != nil {
			t.Fatal(err)
		}

		expectChannel(t, sock, i)
	}

	_ = sock.Close()

	// The gateway learns that the session has ended.
	waitFor(t, "end of the session", func() bool { return bytes.Equal(gw.Statuses(), []byte{5}) })
}

// The gateway ends the connection if a sequence number is wrong.
func TestSecureSocket_ConcurrentSend(t *testing.T) {
	var (
		mu       sync.Mutex
		received int
	)

	gw := ipsecuretest.NewGateway(t)
	gw.Received = func(*ipsecuretest.Session, []byte) {
		mu.Lock()
		defer mu.Unlock()

		received++
	}
	sock, _ := dialSecure(t, gw.Start())

	for range 10 {
		go func() {
			for range 20 {
				_ = sock.Send(&knxnet.DiscRes{})
			}
		}()
	}

	waitFor(t, "packets", func() bool {
		mu.Lock()
		defer mu.Unlock()

		return received == 200
	})
}

func TestSecureSocket_Discard(t *testing.T) {
	sock, session := dialSecure(t, ipsecuretest.NewGateway(t).Start())

	replayed := session.Wrap(discState(1))
	session.SendRaw(replayed)
	expectChannel(t, sock, 1)

	session.SendRaw(replayed)
	session.SendRaw(discState(2))

	// A forged packet with a high sequence number must not block the following ones.
	forged := session.Wrap(discState(3))
	forged[8] = 0xff
	session.SendRaw(forged)

	otherSession := session.Wrap(discState(4))
	otherSession[7]++
	session.SendRaw(otherSession)

	for i := range 38 + 8 {
		if i < 6 {
			continue
		}

		changed := session.Wrap(discState(5))
		changed[i] ^= 1
		session.SendRaw(changed)
	}

	// Neither sessions nor wrappers can be nested.
	session.Send(session.Wrap(discState(6)))
	session.Send(knxnet.AllocAndPack(&knxnet.SessionRes{SessionID: 1}))

	// The inner packet is malformed.
	session.Send([]byte{6, 0x10, 0x02, 0x0a, 0, 99, 7, 0})

	// Skipped sequence numbers are allowed.
	_ = session.Wrap(discState(8))

	session.Send(ipsecuretest.Status(4))
	session.Send(discState(9))
	expectChannel(t, sock, 9)
}

func TestSecureSocket_SessionEnds(t *testing.T) {
	for name, end := range map[string]func(session *ipsecuretest.Session){
		"timeout":         func(session *ipsecuretest.Session) { session.Send(ipsecuretest.Status(3)) },
		"closed":          func(session *ipsecuretest.Session) { session.Send(ipsecuretest.Status(5)) },
		"unauthenticated": func(session *ipsecuretest.Session) { session.Send(ipsecuretest.Status(2)) },
		"connection":      func(session *ipsecuretest.Session) { session.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			sock, session := dialSecure(t, ipsecuretest.NewGateway(t).Start())
			// Only the authenticated gateway may end the session.
			session.SendRaw(ipsecuretest.Status(5))
			session.Send(discState(1))
			expectChannel(t, sock, 1)
			end(session)

			select {
			case msg, open := <-sock.Inbound():
				if open {
					t.Errorf("Got %T", msg)
				}
			case <-time.After(2 * time.Second):
				t.Error("Inbound channel is still open")
			}
		})
	}
}

func TestSecureSocket_Keepalive(t *testing.T) {
	gw := ipsecuretest.NewGateway(t).Start()

	sock, err := knxnet.DialTunnelSecureInterval(t.Context(), gw.Address, testSecureConfig(), 20*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}

	waitFor(t, "keepalive", func() bool { return bytes.HasPrefix(gw.Statuses(), []byte{4, 4, 4}) })

	_ = sock.Close()

	waitFor(t, "end of the session", func() bool { return bytes.HasSuffix(gw.Statuses(), []byte{5}) })

	count := len(gw.Statuses())

	time.Sleep(60 * time.Millisecond)

	if got := len(gw.Statuses()); got != count {
		t.Errorf("Got %d states after the end of the session", got-count)
	}
}

func TestDialTunnelSecure_Rejected(t *testing.T) {
	gw := ipsecuretest.NewGateway(t).Start()

	for _, tt := range []struct {
		name   string
		change func(config *knxnet.SecureConfig)
		want   error
	}{
		{"password", func(c *knxnet.SecureConfig) { c.Password += "x" }, knxnet.SessionAuthenticationFailed},
		{"user", func(c *knxnet.SecureConfig) { c.UserID++ }, knxnet.SessionAuthenticationFailed},
		{"device", func(c *knxnet.SecureConfig) { c.DeviceAuthenticationCode += "x" }, knxnet.ErrDeviceAuthentication},
		{"reserved user", func(c *knxnet.SecureConfig) { c.UserID = 128 }, nil},
		{"no user", func(c *knxnet.SecureConfig) { c.UserID = 0 }, nil},
		{"no device code", func(c *knxnet.SecureConfig) { c.DeviceAuthenticationCode = "" }, nil},
		{"character", func(c *knxnet.SecureConfig) { c.Password = "€" }, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := testSecureConfig()
			tt.change(&config)

			_, err := knxnet.DialTunnelSecure(t.Context(), gw.Address, config)
			if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("Got error %v, want %v", err, tt.want)
			}
		})
	}

	if n := len(gw.Sessions()); n != 0 {
		t.Errorf("Got %d sessions", n)
	}
}

func TestDialTunnelSecure_SkipDeviceAuthentication(t *testing.T) {
	config := testSecureConfig()
	config.DeviceAuthenticationCode, config.SkipDeviceAuthentication = "", true

	sock, err := knxnet.DialTunnelSecure(t.Context(), ipsecuretest.NewGateway(t).Start().Address, config)
	if err != nil {
		t.Fatal(err)
	}

	_ = sock.Close()
}

// With such a public key, the session key would not be secret.
func TestDialTunnelSecure_WeakPublicKey(t *testing.T) {
	gw := ipsecuretest.NewGateway(t)
	gw.PublicKey = make([]byte, 32)
	gw.Start()

	if _, err := knxnet.DialTunnelSecure(t.Context(), gw.Address, testSecureConfig()); err == nil {
		t.Error("Public key should not be accepted")
	}
}

func TestDialTunnelSecure_Timeout(t *testing.T) {
	gw := ipsecuretest.NewGateway(t)
	gw.Silent = true
	gw.Start()

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	if _, err := knxnet.DialTunnelSecure(ctx, gw.Address, testSecureConfig()); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Got error %v", err)
	}
}

func TestSecureConfig_HidesCredentials(t *testing.T) {
	config := testSecureConfig()

	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		for _, value := range []any{config, &config, struct{ C knxnet.SecureConfig }{config}} {
			text := fmt.Sprintf(format, value)
			if strings.Contains(text, config.Password) || strings.Contains(text, config.DeviceAuthenticationCode) {
				t.Errorf("%s of %T reveals the credentials: %s", format, value, text)
			}
		}
	}
}
