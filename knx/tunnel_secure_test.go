// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"errors"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/internal/ipsecuretest"
	"github.com/mobilarte/knx-exp/knx/knxnet"
)

func secureTunnelConfig() TunnelConfig {
	return TunnelConfig{
		ResendInterval: 50 * time.Millisecond, ResponseTimeout: 10 * time.Second,
		Secure: &knxnet.SecureConfig{
			UserID: ipsecuretest.UserID, Password: ipsecuretest.Password,
			DeviceAuthenticationCode: ipsecuretest.DeviceCode,
		},
	}
}

// newSecureTestGateway connects the encryption with the normal test gateway.
func newSecureTestGateway(t *testing.T, handler func(req testRequest) bool) (*testGateway, *ipsecuretest.Gateway) {
	t.Helper()

	secure := ipsecuretest.NewGateway(t)
	gw := &testGateway{address: secure.Address, handler: handler}

	secure.Received = func(session *ipsecuretest.Session, frame []byte) {
		gw.handle(frame, func(res knxnet.ServicePackable) { session.Send(knxnet.AllocAndPack(res)) }, session.Close)
	}
	secure.Start()

	return gw, secure
}

func TestTunnel_Secure(t *testing.T) {
	gw, secure := newSecureTestGateway(t, func(req testRequest) bool {
		if req.service == knxnet.TunnelReqService {
			req.send(&knxnet.TunnelReq{Channel: req.channel, Payload: testTelegram()})
		}

		return false
	})
	config := secureTunnelConfig()
	tunnel := dialTestGateway(t, gw, config)

	// The tunnel must not use the original for reconnecting.
	config.Secure.Password = "changed"

	for link := 1; link <= 2; link++ {
		if err := tunnel.Send(testTelegram()); err != nil {
			t.Fatal(err)
		}

		select {
		case <-tunnel.Inbound():
		case <-time.After(10 * time.Second):
			t.Fatal("There was no message")
		}

		if link == 1 {
			secure.Sessions()[0].Close()
			waitUntil(t, "reconnect", func() bool { return len(gw.find(knxnet.ConnReqService)) == 2 })
		}
	}

	tunnel.Close()
	waitUntil(t, "end of the session", func() bool { return len(secure.Statuses()) == 1 })

	if n := len(gw.find(knxnet.DiscReqService)); n != 1 {
		t.Errorf("Got %d disconnect requests, want 1", n)
	}
}

func TestTunnel_SecureErrors(t *testing.T) {
	gw, _ := newSecureTestGateway(t, nil)

	config := secureTunnelConfig()
	config.Secure.Password = "wrong"

	_, err := NewTunnel(gw.address, knxnet.TunnelLayerData, config)
	if !errors.Is(err, knxnet.SessionAuthenticationFailed) {
		t.Errorf("Wrong password: got error %v", err)
	}

	config = secureTunnelConfig()
	config.Secure.DeviceAuthenticationCode = "wrong"

	_, err = NewTunnel(gw.address, knxnet.TunnelLayerData, config)
	if !errors.Is(err, knxnet.ErrDeviceAuthentication) {
		t.Errorf("Wrong authentication code: got error %v", err)
	}

	silent := ipsecuretest.NewGateway(t)
	silent.Silent = true
	silent.Start()

	config = secureTunnelConfig()
	config.ResponseTimeout = 50 * time.Millisecond

	if _, err = NewTunnel(silent.Address, knxnet.TunnelLayerData, config); !errors.Is(err, ErrResponseTimeout) {
		t.Errorf("No response: got error %v", err)
	}
}

// A tunnel must not try a wrong password again and again.
func TestTunnel_SecurePasswordChanged(t *testing.T) {
	gw, secure := newSecureTestGateway(t, nil)
	tunnel := dialTestGateway(t, gw, secureTunnelConfig())

	secure.RejectLogins.Store(true)
	secure.Sessions()[0].Close()

	select {
	case _, open := <-tunnel.Inbound():
		if open {
			t.Error("Got a message")
		}
	case <-time.After(10 * time.Second):
		t.Error("Tunnel has not ended")
	}
}
