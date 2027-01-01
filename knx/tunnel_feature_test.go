// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// testFeatures adds the tunnelling features to a test gateway.
type testFeatures struct {
	udp     bool
	version uint8

	// It is called for every packet. If it returns true, the packet is not processed any further.
	before func(req testRequest) bool

	mu     sync.Mutex
	link   int
	seq    uint8
	values map[knxnet.InterfaceFeature][]byte
	send   func(res knxnet.ServicePackable)
}

// configure changes the behavior. The gateway is already running, so this needs the lock.
func (ft *testFeatures) configure(version uint8, before func(req testRequest) bool) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	ft.version, ft.before = version, before
}

func (ft *testFeatures) handle(req testRequest) bool {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	if req.link != ft.link {
		ft.link, ft.seq, ft.send = req.link, 0, req.send
		ft.values = map[knxnet.InterfaceFeature][]byte{
			knxnet.FeatureBusConnectionStatus: {1},
			knxnet.FeatureIndividualAddress:   {0x11, 0x01},
			knxnet.FeatureInfoServiceEnable:   {0},
		}
	}

	if ft.before != nil && ft.before(req) {
		return true
	}

	switch req.service {
	case knxnet.DescrReqService:
		req.send(testDescriptionRes(ft.version))

	case knxnet.TunnelFeatureGetService, knxnet.TunnelFeatureSetService:
		// Older gateways ignore the request.
		if ft.version < 2 {
			return true
		}

		if ft.udp {
			req.send(&knxnet.TunnelRes{Channel: req.channel, SeqNumber: req.seqNumber})
		}

		ft.respond(req)

	default:
		return false
	}

	return true
}

func (ft *testFeatures) respond(req testRequest) {
	id := knxnet.InterfaceFeature(req.frame[10])
	res := &knxnet.TunnelFeatureRes{Channel: req.channel, SeqNumber: ft.seq, Feature: id}

	value, known := ft.values[id]

	switch {
	case !known:
		res.Code = knxnet.ReturnAddressVoid
	case req.service == knxnet.TunnelFeatureGetService:
		res.Value = value
	case id == knxnet.FeatureBusConnectionStatus:
		res.Code, res.Value = knxnet.ReturnAccessReadOnly, req.frame[12:]
	default:
		ft.values[id] = bytes.Clone(req.frame[12:])
		res.Value = ft.values[id]
	}

	ft.seq++
	req.send(res)
}

// report sends a change to the client, if the client has enabled this.
func (ft *testFeatures) report(id knxnet.InterfaceFeature, value []byte) bool {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	if !bytes.Equal(ft.values[knxnet.FeatureInfoServiceEnable], []byte{1}) {
		return false
	}

	ft.send(&knxnet.TunnelFeatureInfo{Channel: uint8(ft.link), SeqNumber: ft.seq, Feature: id, Value: value})
	ft.seq++

	return true
}

func testDescriptionRes(version uint8) knxnet.ServicePackable {
	device := make([]byte, 54)
	device[0], device[1] = 54, 1

	return testRes{knxnet.DescrResService, append(device, 6, 2, 2, version, 4, version)}
}

// forFeatures runs the test with UDP and TCP.
func forFeatures(t *testing.T, test func(t *testing.T, gw *testGateway, ft *testFeatures, config TunnelConfig)) {
	t.Helper()

	config := TunnelConfig{ResendInterval: 50 * time.Millisecond, ResponseTimeout: 2 * time.Second}

	t.Run("UDP", func(t *testing.T) {
		ft := &testFeatures{udp: true, version: 2}
		test(t, newTestGatewayUDP(t, ft.handle), ft, config)
	})

	t.Run("TCP", func(t *testing.T) {
		ft := &testFeatures{version: 2}
		config := config
		config.UseTCP = true
		test(t, newTestGatewayTCP(t, ft.handle), ft, config)
	})
}

func expectInfo(t *testing.T, tunnel *Tunnel, id knxnet.InterfaceFeature, value []byte) {
	t.Helper()

	select {
	case info := <-tunnel.FeatureInfo():
		if info.Feature != id || !bytes.Equal(info.Value, value) {
			t.Errorf("Got %v with value % x, want %v with % x", info.Feature, info.Value, id, value)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("There was no information about %v", id)
	}
}

func TestTunnel_Features(t *testing.T) {
	forFeatures(t, func(t *testing.T, gw *testGateway, ft *testFeatures, config TunnelConfig) {
		tunnel := dialTestGateway(t, gw, config)

		value, err := tunnel.GetFeature(knxnet.FeatureBusConnectionStatus)
		if err != nil || !bytes.Equal(value, []byte{1}) {
			t.Errorf("Got value % x and error %v", value, err)
		}

		_, err = tunnel.GetFeature(0x42)
		if !errors.Is(err, knxnet.ReturnAddressVoid) {
			t.Errorf("Unknown feature: got error %v", err)
		}

		err = tunnel.SetFeature(knxnet.FeatureBusConnectionStatus, []byte{0})
		if !errors.Is(err, knxnet.ReturnAccessReadOnly) {
			t.Errorf("Read only feature: got error %v", err)
		}

		// The sequence number is shared with the other requests.
		if err = tunnel.Send(testTelegram()); err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if err = tunnel.SetFeature(knxnet.FeatureIndividualAddress, []byte{0x11, 0x07}); err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if addr := tunnel.IndividualAddr(); addr != cemi.NewIndividualAddr3(1, 1, 7) {
			t.Errorf("Got address %v, want 1.1.7", addr)
		}

		if ft.udp {
			if seq := gw.find(knxnet.TunnelReqService)[0].seqNumber; seq != 3 {
				t.Errorf("Tunnel request has sequence number %d, want 3", seq)
			}

			waitUntil(t, "acknowledgements", func() bool { return len(gw.find(knxnet.TunnelResService)) == 4 })

			for i, res := range gw.find(knxnet.TunnelResService) {
				if int(res.seqNumber) != i {
					t.Errorf("Acknowledgement %d has sequence number %d", i, res.seqNumber)
				}
			}
		} else if n := len(gw.find(knxnet.TunnelResService)); n != 0 {
			t.Errorf("Got %d acknowledgements via TCP", n)
		}

		if n := len(gw.find(knxnet.DescrReqService)); n != 1 {
			t.Errorf("Got %d description requests, want 1", n)
		}

		if n := len(gw.find(knxnet.ConnReqService)); n != 1 {
			t.Errorf("Got %d connections, want 1", n)
		}
	})
}

func TestTunnel_SetFeatureInvalidValue(t *testing.T) {
	gw := newTestGatewayUDP(t, (&testFeatures{udp: true, version: 2}).handle)
	tunnel := dialTestGateway(t, gw, TunnelConfig{})

	for _, value := range [][]byte{nil, make([]byte, 256)} {
		if err := tunnel.SetFeature(knxnet.FeatureInfoServiceEnable, value); err == nil {
			t.Errorf("Value with %d bytes should not be accepted", len(value))
		}
	}

	if n := len(gw.find(knxnet.TunnelFeatureSetService)); n != 0 {
		t.Errorf("Got %d requests", n)
	}
}

// A gateway without the features ignores requests. This must not end the connection.
func TestTunnel_FeaturesNotSupported(t *testing.T) {
	forFeatures(t, func(t *testing.T, gw *testGateway, ft *testFeatures, config TunnelConfig) {
		ft.configure(1, nil)
		tunnel := dialTestGateway(t, gw, config)
		start := time.Now()

		if _, err := tunnel.GetFeature(knxnet.FeatureBusConnectionStatus); !errors.Is(err, ErrFeaturesNotSupported) {
			t.Errorf("Get: got error %v, want %v", err, ErrFeaturesNotSupported)
		}

		err := tunnel.SetFeature(knxnet.FeatureInfoServiceEnable, []byte{1})
		if !errors.Is(err, ErrFeaturesNotSupported) {
			t.Errorf("Set: got error %v, want %v", err, ErrFeaturesNotSupported)
		}

		expectFast(t, "Checking the support", start)

		if err := tunnel.Send(testTelegram()); err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if n := len(gw.find(knxnet.ConnReqService)); n != 1 {
			t.Errorf("Got %d connections, want 1", n)
		}

		if n := len(gw.find(knxnet.TunnelFeatureGetService)); n != 0 {
			t.Errorf("Got %d feature requests, want none", n)
		}
	})
}

// Lost packets are repeated with the same sequence number.
func TestTunnel_FeatureRepeated(t *testing.T) {
	lost := make(map[knxnet.ServiceID]bool)
	ft := &testFeatures{udp: true, version: 2, before: func(req testRequest) bool {
		first := !lost[req.service]
		lost[req.service] = true

		return first && (req.service == knxnet.DescrReqService || req.service == knxnet.TunnelFeatureGetService)
	}}
	gw := newTestGatewayUDP(t, ft.handle)
	tunnel := dialTestGateway(t, gw, TunnelConfig{
		ResendInterval: 50 * time.Millisecond, ResponseTimeout: 400 * time.Millisecond,
	})

	if _, err := tunnel.GetFeature(knxnet.FeatureBusConnectionStatus); err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	reqs := gw.find(knxnet.TunnelFeatureGetService)
	if len(reqs) != 2 || reqs[0].seqNumber != 0 || reqs[1].seqNumber != 0 {
		t.Errorf("Got %d requests, want 2 with the sequence number 0", len(reqs))
	}
}

// If the gateway confirms the request but does not respond, the connection can still be used.
func TestTunnel_FeatureResponseTimeout(t *testing.T) {
	ft := &testFeatures{udp: true, version: 2, before: func(req testRequest) bool {
		if req.service != knxnet.TunnelFeatureGetService || req.frame[10] != 3 {
			return false
		}

		req.send(&knxnet.TunnelRes{Channel: req.channel, SeqNumber: req.seqNumber})

		return true
	}}
	gw := newTestGatewayUDP(t, ft.handle)
	tunnel := dialTestGateway(t, gw, TunnelConfig{ResponseTimeout: 200 * time.Millisecond})

	if _, err := tunnel.GetFeature(knxnet.FeatureBusConnectionStatus); !errors.Is(err, ErrResponseTimeout) {
		t.Errorf("Got error %v, want %v", err, ErrResponseTimeout)
	}

	if _, err := tunnel.GetFeature(knxnet.FeatureIndividualAddress); err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if n := len(gw.find(knxnet.ConnReqService)); n != 1 {
		t.Errorf("Got %d connections, want 1", n)
	}
}

// The end of the connection aborts a pending request.
func TestTunnel_FeatureConnectionLost(t *testing.T) {
	ft := &testFeatures{udp: true, version: 2, before: func(req testRequest) bool {
		if req.service != knxnet.TunnelFeatureGetService || req.link != 1 {
			return false
		}

		req.send(&knxnet.TunnelRes{Channel: req.channel, SeqNumber: req.seqNumber})
		req.send(&knxnet.DiscReq{Channel: req.channel})

		return true
	}}
	gw := newTestGatewayUDP(t, ft.handle)
	tunnel := dialTestGateway(t, gw, TunnelConfig{ResendInterval: 50 * time.Millisecond})
	start := time.Now()

	if _, err := tunnel.GetFeature(knxnet.FeatureBusConnectionStatus); !errors.Is(err, ErrConnectionLost) {
		t.Errorf("Got error %v, want %v", err, ErrConnectionLost)
	}

	if _, err := tunnel.GetFeature(knxnet.FeatureBusConnectionStatus); err != nil {
		t.Errorf("Unexpected error after reconnect: %v", err)
	}

	expectFast(t, "Reading", start)
}

// Gateways forget that the client wants to be informed when the connection ends.
func TestTunnel_FeatureInfo(t *testing.T) {
	forFeatures(t, func(t *testing.T, gw *testGateway, ft *testFeatures, config TunnelConfig) {
		// Reconnecting must request the new address, as the old one may no longer exist.
		ft.configure(2, func(req testRequest) bool {
			if req.service == knxnet.ConnReqService {
				req.send(testRes{knxnet.ConnResService, append([]byte{
					uint8(req.link), 0, 8, 1, 0, 0, 0, 0, 0, 0, 4, 4,
				}, req.frame[len(req.frame)-2:]...)})
			}

			return req.service == knxnet.ConnReqService
		})
		config.IndividualAddr = cemi.NewIndividualAddr3(1, 1, 1)
		tunnel := dialTestGateway(t, gw, config)

		if ft.report(knxnet.FeatureBusConnectionStatus, []byte{0}) {
			t.Error("The service should not be enabled")
		}

		if err := tunnel.SetFeature(knxnet.FeatureInfoServiceEnable, []byte{1}); err != nil {
			t.Fatal(err)
		}

		ft.report(knxnet.FeatureBusConnectionStatus, []byte{0})
		expectInfo(t, tunnel, knxnet.FeatureBusConnectionStatus, []byte{0})

		ft.report(knxnet.FeatureIndividualAddress, []byte{0x11, 0x09})
		expectInfo(t, tunnel, knxnet.FeatureIndividualAddress, []byte{0x11, 0x09})

		want := cemi.NewIndividualAddr3(1, 1, 9)
		if addr := tunnel.IndividualAddr(); addr != want {
			t.Errorf("Got address %v, want %v", addr, want)
		}

		ft.mu.Lock()
		ft.send(&knxnet.DiscReq{Channel: 1})
		ft.mu.Unlock()

		waitUntil(t, "information after the reconnect", func() bool {
			ft.mu.Lock()
			link := ft.link
			ft.mu.Unlock()

			return link == 2 && ft.report(knxnet.FeatureBusConnectionStatus, []byte{1})
		})
		expectInfo(t, tunnel, knxnet.FeatureBusConnectionStatus, []byte{1})

		if addr := tunnel.IndividualAddr(); addr != want {
			t.Errorf("Got address %v after the reconnect, want %v", addr, want)
		}

		tunnel.Close()

		if _, open := <-tunnel.FeatureInfo(); open {
			t.Error("Channel is still open")
		}
	})
}

// After the service has been disabled, a reconnect must not enable it again.
func TestTunnel_FeatureInfoDisabled(t *testing.T) {
	ft := &testFeatures{udp: true, version: 2}
	gw := newTestGatewayUDP(t, ft.handle)
	tunnel := dialTestGateway(t, gw, TunnelConfig{ResendInterval: 50 * time.Millisecond})

	for _, value := range []byte{1, 0} {
		if err := tunnel.SetFeature(knxnet.FeatureInfoServiceEnable, []byte{value}); err != nil {
			t.Fatal(err)
		}
	}

	ft.mu.Lock()
	ft.send(&knxnet.DiscReq{Channel: 1})
	ft.mu.Unlock()

	waitUntil(t, "reconnect", func() bool { return len(gw.find(knxnet.ConnReqService)) == 2 })
	time.Sleep(100 * time.Millisecond)

	if n := len(gw.find(knxnet.TunnelFeatureSetService)); n != 2 {
		t.Errorf("Got %d requests, want 2", n)
	}
}

// Nobody has to read the information. Other messages must still arrive.
func TestTunnel_FeatureInfoNotRead(t *testing.T) {
	forFeatures(t, func(t *testing.T, gw *testGateway, ft *testFeatures, config TunnelConfig) {
		tunnel := dialTestGateway(t, gw, config)

		if err := tunnel.SetFeature(knxnet.FeatureInfoServiceEnable, []byte{1}); err != nil {
			t.Fatal(err)
		}

		for range 2 * inboundBufferSize {
			ft.report(knxnet.FeatureBusConnectionStatus, []byte{1})
			time.Sleep(time.Millisecond)
		}

		if _, err := tunnel.GetFeature(knxnet.FeatureBusConnectionStatus); err != nil {
			t.Errorf("Unexpected error: %v", err)
		}
	})
}

func TestTrimFeature(t *testing.T) {
	for _, tt := range []struct {
		id          knxnet.InterfaceFeature
		value, want []byte
	}{
		{knxnet.FeatureBusConnectionStatus, []byte{1}, []byte{1}},
		{knxnet.FeatureBusConnectionStatus, []byte{1, 0}, []byte{1}},
		{knxnet.FeatureBusConnectionStatus, []byte{1, 2}, []byte{1, 2}},
		{knxnet.FeatureIndividualAddress, []byte{0x11, 0}, []byte{0x11, 0}},
		{knxnet.FeatureBusConnectionStatus, nil, nil},
	} {
		if got := trimFeature(tt.id, tt.value); !bytes.Equal(got, tt.want) {
			t.Errorf("%v: got % x, want % x", tt.id, got, tt.want)
		}
	}
}
