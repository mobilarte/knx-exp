// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// testRequest is a packet which the test gateway has received.
type testRequest struct {
	service knxnet.ServiceID

	// Number of the connection the packet belongs to, starting at 1. It is also used as channel.
	link int

	// The complete packet.
	frame []byte

	// Channel and sequence number, if the packet contains them.
	channel, seqNumber uint8

	send  func(res knxnet.ServicePackable)
	close func()
}

// testGateway is a gateway on the loopback interface. It accepts connections and acknowledges
// requests, unless the handler returns true.
type testGateway struct {
	address string
	stop    func()

	mu       sync.Mutex
	handler  func(req testRequest) bool
	links    int
	requests []testRequest
}

func (gw *testGateway) handle(frame []byte, send func(res knxnet.ServicePackable), closeConn func()) {
	gw.mu.Lock()
	defer gw.mu.Unlock()

	req := testRequest{
		service: knxnet.ServiceID(binary.BigEndian.Uint16(frame[2:])),
		frame:   bytes.Clone(frame),
		send:    send,
		close:   closeConn,
	}

	switch req.service {
	case knxnet.ConnReqService:
		gw.links++
	case knxnet.TunnelReqService, knxnet.TunnelResService,
		knxnet.TunnelFeatureGetService, knxnet.TunnelFeatureSetService:
		req.channel, req.seqNumber = frame[7], frame[8]
	default:
		req.channel = frame[6]
	}

	req.link = gw.links
	gw.requests = append(gw.requests, req)

	if gw.handler != nil && gw.handler(req) {
		return
	}

	switch req.service {
	case knxnet.ConnReqService:
		send(testConnRes(req.link))
	case knxnet.ConnStateReqService:
		send(testRes{knxnet.ConnStateResService, []byte{req.channel, 0}})
	case knxnet.TunnelReqService:
		send(&knxnet.TunnelRes{Channel: req.channel, SeqNumber: req.seqNumber})
	}
}

// find returns the received packets of a service.
func (gw *testGateway) find(service knxnet.ServiceID) []testRequest {
	gw.mu.Lock()
	defer gw.mu.Unlock()

	var found []testRequest

	for _, req := range gw.requests {
		if req.service == service {
			found = append(found, req)
		}
	}

	return found
}

// testRes packs responses which the library only needs to unpack.
type testRes struct {
	service knxnet.ServiceID
	data    []byte
}

func (res testRes) Service() knxnet.ServiceID { return res.service }
func (res testRes) Size() uint                { return uint(len(res.data)) }
func (res testRes) Pack(buffer []byte)        { copy(buffer, res.data) }

func testConnRes(channel int) knxnet.ServicePackable {
	return testConnResFor(channel, &net.UDPAddr{IP: net.IPv4zero})
}

// testConnResFor contains the given data endpoint.
func testConnResFor(channel int, data *net.UDPAddr) knxnet.ServicePackable {
	ip := data.IP.To4()

	return testRes{knxnet.ConnResService, []byte{
		uint8(channel), 0,
		8, 1, ip[0], ip[1], ip[2], ip[3], uint8(data.Port >> 8), uint8(data.Port),
		4, 4, 0x11, 0x01,
	}}
}

func newTestGatewayUDP(t *testing.T, handler func(req testRequest) bool) *testGateway {
	t.Helper()

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	gw := &testGateway{address: conn.LocalAddr().String(), handler: handler, stop: func() { _ = conn.Close() }}
	t.Cleanup(gw.stop)

	go func() {
		buffer := make([]byte, 1024)

		for {
			n, client, err := conn.ReadFromUDP(buffer)
			if errors.Is(err, net.ErrClosed) {
				return
			} else if err != nil {
				continue
			}

			gw.handle(buffer[:n], func(res knxnet.ServicePackable) {
				_, _ = conn.WriteToUDP(knxnet.AllocAndPack(res), client)
			}, func() {})
		}
	}()

	return gw
}

func newTestGatewayTCP(t *testing.T, handler func(req testRequest) bool) *testGateway {
	t.Helper()

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	gw := &testGateway{
		address: listener.Addr().String(),
		handler: handler,
		stop:    func() { _ = listener.Close() },
	}
	t.Cleanup(gw.stop)

	serve := func(conn net.Conn) {
		defer func() { _ = conn.Close() }()

		for {
			header := make([]byte, 6)
			if _, err := io.ReadFull(conn, header); err != nil {
				return
			}

			body := make([]byte, binary.BigEndian.Uint16(header[4:])-6)
			if _, err := io.ReadFull(conn, body); err != nil {
				return
			}

			gw.handle(append(header, body...), func(res knxnet.ServicePackable) {
				_, _ = conn.Write(knxnet.AllocAndPack(res))
			}, func() { _ = conn.Close() })
		}
	}

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go serve(conn)
		}
	}()

	return gw
}

func dialTestGateway(t *testing.T, gw *testGateway, config TunnelConfig) *Tunnel {
	t.Helper()

	tunnel, err := NewTunnel(gw.address, knxnet.TunnelLayerData, config)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(tunnel.Close)

	return tunnel
}

func testTelegram() cemi.Message {
	return &cemi.LDataReq{LData: buildGroupOutbound(GroupEvent{
		Command: GroupWrite, Destination: 1, Data: []byte{1},
	})}
}

// waitUntil fails the test if the condition does not become true.
func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()

	// Deriving the keys for KNX IP Secure takes long with the race detector on a busy computer.
	for deadline := time.Now().Add(20 * time.Second); !condition(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("Timeout while waiting for: %s", what)
		}
	}
}

func expectFast(t *testing.T, what string, start time.Time) {
	t.Helper()

	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("%s took %v", what, elapsed)
	}
}

func TestTunnel_Close(t *testing.T) {
	gw := newTestGatewayUDP(t, nil)
	tunnel := dialTestGateway(t, gw, TunnelConfig{})

	tunnel.Close()
	tunnel.Close()

	waitUntil(t, "disconnect request", func() bool { return len(gw.find(knxnet.DiscReqService)) == 1 })

	if channel := gw.find(knxnet.DiscReqService)[0].channel; channel != 1 {
		t.Errorf("Disconnect request for channel %d, want 1", channel)
	}

	if _, open := <-tunnel.Inbound(); open {
		t.Error("Inbound channel is still open")
	}

	start := time.Now()

	if err := tunnel.Send(testTelegram()); err == nil {
		t.Error("Sending through a closed tunnel should not succeed")
	}

	expectFast(t, "Send", start)
}

// Close must not wait until reconnecting has failed.
func TestTunnel_CloseDuringReconnect(t *testing.T) {
	gw := newTestGatewayUDP(t, func(req testRequest) bool {
		if req.service == knxnet.ConnReqService && req.link == 1 {
			req.send(testConnRes(1))
			req.send(&knxnet.DiscReq{Channel: 1})
		}

		return true
	})
	tunnel := dialTestGateway(t, gw, TunnelConfig{
		ResendInterval: 50 * time.Millisecond, ResponseTimeout: 4 * time.Second,
	})

	waitUntil(t, "reconnect", func() bool { return len(gw.find(knxnet.ConnReqService)) > 1 })

	start := time.Now()

	tunnel.Close()
	expectFast(t, "Close", start)
}

// A pending request must not delay the reconnect. The next one uses the new connection.
func TestTunnel_DisconnectDuringSend(t *testing.T) {
	gw := newTestGatewayUDP(t, func(req testRequest) bool {
		if req.service == knxnet.TunnelReqService && req.link == 1 {
			req.send(&knxnet.DiscReq{Channel: 1})
			return true
		}

		return false
	})
	tunnel := dialTestGateway(t, gw, TunnelConfig{
		ResendInterval: 50 * time.Millisecond, ResponseTimeout: 4 * time.Second,
	})

	start := time.Now()

	if err := tunnel.Send(testTelegram()); !errors.Is(err, ErrConnectionLost) {
		t.Errorf("Got error %v, want %v", err, ErrConnectionLost)
	}

	if err := tunnel.Send(testTelegram()); err != nil {
		t.Errorf("Unexpected error after reconnect: %v", err)
	}

	expectFast(t, "Sending", start)

	reqs := gw.find(knxnet.TunnelReqService)
	if last := reqs[len(reqs)-1]; last.channel != 2 || last.seqNumber != 0 {
		t.Errorf("Got channel %d and sequence number %d, want 2 and 0", last.channel, last.seqNumber)
	}
}

// If a request is not confirmed, its sequence number must not be used for another one.
func TestTunnel_ReconnectAfterSendTimeout(t *testing.T) {
	gw := newTestGatewayUDP(t, func(req testRequest) bool {
		return req.service == knxnet.TunnelReqService && req.link == 1
	})
	tunnel := dialTestGateway(t, gw, TunnelConfig{
		ResendInterval: 50 * time.Millisecond, ResponseTimeout: 4 * time.Second,
	})

	start := time.Now()

	if err := tunnel.Send(testTelegram()); !errors.Is(err, ErrResponseTimeout) {
		t.Fatalf("Got error %v, want %v", err, ErrResponseTimeout)
	}

	expectFast(t, "Send", start)

	// The request is repeated once.
	if reqs := gw.find(knxnet.TunnelReqService); len(reqs) != 2 || reqs[1].seqNumber != 0 {
		t.Errorf("Got unexpected requests: %+v", reqs)
	}

	waitUntil(t, "reconnect", func() bool { return len(gw.find(knxnet.ConnReqService)) == 2 })

	if err := tunnel.Send(testTelegram()); err != nil {
		t.Errorf("Unexpected error after reconnect: %v", err)
	}

	if reqs := gw.find(knxnet.DiscReqService); len(reqs) != 1 || reqs[0].channel != 1 {
		t.Errorf("Channel 1 has not been released: %+v", reqs)
	}
}

func TestTunnel_ReconnectTCP(t *testing.T) {
	gw := newTestGatewayTCP(t, func(req testRequest) bool {
		// The first connection breaks when it is used.
		if req.service == knxnet.TunnelReqService && req.link == 1 {
			req.close()
			return true
		}

		if req.service == knxnet.TunnelReqService {
			req.send(&knxnet.TunnelReq{Channel: 2, Payload: testTelegram()})
			return true
		}

		return false
	})
	tunnel := dialTestGateway(t, gw, TunnelConfig{
		UseTCP: true, ResendInterval: 50 * time.Millisecond, ReconnectTimeout: 500 * time.Millisecond,
	})

	_ = tunnel.Send(testTelegram())

	waitUntil(t, "reconnect", func() bool { return len(gw.find(knxnet.ConnReqService)) == 2 })

	if err := tunnel.Send(testTelegram()); err != nil {
		t.Errorf("Unexpected error after reconnect: %v", err)
	}

	select {
	case _, open := <-tunnel.Inbound():
		if !open {
			t.Fatal("Inbound channel is closed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("No message received after reconnect")
	}

	// If the gateway stays away, the tunnel must give up.
	gw.stop()
	gw.find(knxnet.TunnelReqService)[1].close()

	select {
	case _, open := <-tunnel.Inbound():
		if open {
			t.Error("Unexpected message")
		}
	case <-time.After(10 * time.Second):
		t.Error("Tunnel did not give up")
	}
}

// If the gateway does not respond to several heartbeats in a row, the tunnel must reconnect.
func TestTunnel_HeartbeatFails(t *testing.T) {
	gw := newTestGatewayUDP(t, func(req testRequest) bool {
		return req.service == knxnet.ConnStateReqService && req.link == 1
	})
	tunnel := dialTestGateway(t, gw, TunnelConfig{
		ResendInterval: 10 * time.Millisecond, HeartbeatInterval: 20 * time.Millisecond,
		ResponseTimeout: 100 * time.Millisecond,
	})

	waitUntil(t, "successful heartbeats", func() bool {
		reqs := gw.find(knxnet.ConnStateReqService)
		return len(reqs) > 0 && reqs[len(reqs)-1].link == 2
	})
	time.Sleep(200 * time.Millisecond)
	tunnel.Close()

	first := 0

	for _, req := range gw.find(knxnet.ConnStateReqService) {
		if req.channel == 1 {
			first++
		}
	}

	if first != 4 {
		t.Errorf("Got %d heartbeats, want 4", first)
	}

	if links := len(gw.find(knxnet.ConnReqService)); links != 2 {
		t.Errorf("Got %d connections, want 2", links)
	}
}

// A few failed heartbeats must not end the connection.
func TestTunnel_HeartbeatRecovers(t *testing.T) {
	count := 0
	gw := newTestGatewayUDP(t, func(req testRequest) bool {
		if req.service != knxnet.ConnStateReqService {
			return false
		}

		count++

		switch count {
		case 1:
			return true
		case 2, 3:
			req.send(testRes{knxnet.ConnStateResService, []byte{req.channel, knxnet.ErrKNXConnection}})
			return true
		default:
			return false
		}
	})
	dialTestGateway(t, gw, TunnelConfig{
		ResendInterval: 10 * time.Millisecond, HeartbeatInterval: 20 * time.Millisecond,
		ResponseTimeout: 100 * time.Millisecond,
	})

	waitUntil(t, "heartbeats", func() bool { return len(gw.find(knxnet.ConnStateReqService)) > 6 })

	if links := len(gw.find(knxnet.ConnReqService)); links != 1 {
		t.Errorf("Got %d connections, want 1", links)
	}
}

// A rejected request must be repeated like an unconfirmed one.
func TestTunnel_RejectedRequest(t *testing.T) {
	count := 0
	gw := newTestGatewayUDP(t, func(req testRequest) bool {
		if req.service != knxnet.TunnelReqService {
			return false
		}

		count++
		if count == 2 {
			return false
		}

		req.send(&knxnet.TunnelRes{
			Channel: req.channel, SeqNumber: req.seqNumber, Status: knxnet.ErrDataConnection,
		})

		return true
	})
	tunnel := dialTestGateway(t, gw, TunnelConfig{ResendInterval: 200 * time.Millisecond})

	// The second attempt succeeds.
	if err := tunnel.Send(testTelegram()); err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if links := len(gw.find(knxnet.ConnReqService)); links != 1 {
		t.Errorf("Got %d connections, want 1", links)
	}

	// Both attempts fail.
	if err := tunnel.Send(testTelegram()); !errors.Is(err, knxnet.ErrCode(knxnet.ErrDataConnection)) {
		t.Errorf("Got error %v, want %v", err, knxnet.ErrCode(knxnet.ErrDataConnection))
	}

	if reqs := len(gw.find(knxnet.TunnelReqService)); reqs != 4 {
		t.Errorf("Got %d requests, want 4", reqs)
	}

	waitUntil(t, "reconnect", func() bool { return len(gw.find(knxnet.ConnReqService)) == 2 })
}

// Repeating the connection request could reserve several channels, unless the gateway is busy.
func TestTunnel_ConnectionRequests(t *testing.T) {
	silent := newTestGatewayUDP(t, func(testRequest) bool { return true })
	config := TunnelConfig{ResendInterval: 20 * time.Millisecond, ResponseTimeout: 300 * time.Millisecond}

	_, err := NewTunnel(silent.address, knxnet.TunnelLayerData, config)
	if !errors.Is(err, ErrResponseTimeout) {
		t.Errorf("Got error %v, want %v", err, ErrResponseTimeout)
	}

	if reqs := len(silent.find(knxnet.ConnReqService)); reqs != 1 {
		t.Errorf("Got %d requests, want 1", reqs)
	}

	busy := newTestGatewayUDP(t, func(req testRequest) bool {
		if req.link < 3 {
			req.send(&knxnet.ConnRes{Status: knxnet.ErrNoMoreConnections})
			return true
		}

		return false
	})
	dialTestGateway(t, busy, config)

	if reqs := len(busy.find(knxnet.ConnReqService)); reqs != 3 {
		t.Errorf("Got %d requests, want 3", reqs)
	}
}

// Tunnel requests and responses use the data endpoint, everything else the control endpoint.
func TestTunnel_DataEndpoint(t *testing.T) {
	data := newTestGatewayUDP(t, func(req testRequest) bool {
		if req.service == knxnet.TunnelReqService {
			req.send(&knxnet.TunnelReq{Channel: req.channel, Payload: testTelegram()})
		}

		return false
	})

	dataAddr, err := net.ResolveUDPAddr("udp4", data.address)
	if err != nil {
		t.Fatal(err)
	}

	control := newTestGatewayUDP(t, func(req testRequest) bool {
		if req.service == knxnet.ConnReqService {
			req.send(testConnResFor(1, dataAddr))
			return true
		}

		return false
	})
	tunnel := dialTestGateway(t, control, TunnelConfig{HeartbeatInterval: 20 * time.Millisecond})

	if err := tunnel.Send(testTelegram()); err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	select {
	case <-tunnel.Inbound():
	case <-time.After(5 * time.Second):
		t.Error("No message received")
	}

	waitUntil(t, "response", func() bool { return len(data.find(knxnet.TunnelResService)) == 1 })
	waitUntil(t, "heartbeat", func() bool { return len(control.find(knxnet.ConnStateReqService)) > 0 })

	if reqs := control.find(knxnet.TunnelReqService); len(reqs) > 0 {
		t.Errorf("Control endpoint got tunnel requests: %+v", reqs)
	}
}

// Behind a NAT router, the gateway reports an address that cannot be used.
func TestTunnel_ForeignDataEndpoint(t *testing.T) {
	gw := newTestGatewayUDP(t, func(req testRequest) bool {
		if req.service == knxnet.ConnReqService {
			req.send(testConnResFor(1, &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 3671}))
			return true
		}

		return false
	})
	tunnel := dialTestGateway(t, gw, TunnelConfig{ResendInterval: 200 * time.Millisecond})

	if err := tunnel.Send(testTelegram()); err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
}

// While reconnecting, the tunnel must ask again after a temporary refusal. Other refusals are final,
// and so is any of these refusals of the first connection.
func TestTunnel_ReconnectRefused(t *testing.T) {
	config := TunnelConfig{ResendInterval: 20 * time.Millisecond, ReconnectTimeout: 5 * time.Second}

	// The gateway accepts the first connection and refuses the next three.
	dial := func(t *testing.T, status knxnet.ErrCode) (*testGateway, *Tunnel) {
		gw := newTestGatewayUDP(t, func(req testRequest) bool {
			if req.service != knxnet.ConnReqService || req.link == 1 || req.link > 4 {
				return false
			}

			req.send(&knxnet.ConnRes{Status: status})

			return true
		})
		tunnel := dialTestGateway(t, gw, config)

		first := gw.find(knxnet.ConnReqService)[0]
		first.send(&knxnet.DiscReq{Channel: 1})

		return gw, tunnel
	}

	for name, status := range map[string]knxnet.ErrCode{
		"KNX connection": knxnet.ErrKNXConnection,
		"address in use": knxnet.ErrConnectionInUse,
	} {
		t.Run(name, func(t *testing.T) {
			gw, tunnel := dial(t, status)

			waitUntil(t, "reconnect", func() bool { return len(gw.find(knxnet.ConnReqService)) == 5 })

			if err := tunnel.Send(testTelegram()); err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}

	t.Run("connection type", func(t *testing.T) {
		gw, tunnel := dial(t, knxnet.ErrConnectionType)

		select {
		case _, open := <-tunnel.Inbound():
			if open {
				t.Error("Unexpected message")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("Tunnel has not ended")
		}

		if reqs := len(gw.find(knxnet.ConnReqService)); reqs != 2 {
			t.Errorf("Got %d connection requests, want 2", reqs)
		}
	})

	t.Run("first connection", func(t *testing.T) {
		gw := newTestGatewayUDP(t, func(req testRequest) bool {
			req.send(&knxnet.ConnRes{Status: knxnet.ErrKNXConnection})
			return true
		})

		_, err := NewTunnel(gw.address, knxnet.TunnelLayerData, config)
		if !errors.Is(err, knxnet.ErrCode(knxnet.ErrKNXConnection)) {
			t.Errorf("Got error %v, want %v", err, knxnet.ErrCode(knxnet.ErrKNXConnection))
		}
	})
}

// The tunnel reports the address that the gateway has assigned, also after reconnecting.
func TestTunnel_IndividualAddr(t *testing.T) {
	gw := newTestGatewayUDP(t, func(req testRequest) bool {
		if req.service != knxnet.ConnReqService {
			return false
		}

		req.send(&knxnet.ConnRes{
			Channel:        uint8(req.link),
			Control:        knxnet.HostInfo{Protocol: knxnet.UDP4},
			IndividualAddr: cemi.NewIndividualAddr3(1, 1, uint8(req.link)),
		})

		return true
	})
	tunnel := dialTestGateway(t, gw, TunnelConfig{ResendInterval: 20 * time.Millisecond})

	if got, want := tunnel.IndividualAddr(), cemi.NewIndividualAddr3(1, 1, 1); got != want {
		t.Errorf("Got address %v, want %v", got, want)
	}

	first := gw.find(knxnet.ConnReqService)[0]
	if size := len(first.frame); size != 26 {
		t.Errorf("Connection request without address has %d bytes, want 26", size)
	}

	first.send(&knxnet.DiscReq{Channel: 1})

	waitUntil(t, "new address", func() bool {
		return tunnel.IndividualAddr() == cemi.NewIndividualAddr3(1, 1, 2)
	})
}

// A requested address must be part of every connection request.
func TestTunnel_RequestIndividualAddr(t *testing.T) {
	config := TunnelConfig{
		ResendInterval: 20 * time.Millisecond,
		IndividualAddr: cemi.NewIndividualAddr3(1, 1, 1), // assigned by the test gateway
	}

	gw := newTestGatewayUDP(t, nil)
	dialTestGateway(t, gw, config)

	gw.find(knxnet.ConnReqService)[0].send(&knxnet.DiscReq{Channel: 1})
	waitUntil(t, "reconnect", func() bool { return len(gw.find(knxnet.ConnReqService)) == 2 })

	for _, req := range gw.find(knxnet.ConnReqService) {
		if info := req.frame[22:]; !bytes.Equal(info, []byte{6, 4, 2, 0, 0x11, 0x01}) {
			t.Errorf("Got request information % x", info)
		}
	}

	// The reason must be visible if the gateway refuses the first connection.
	used := newTestGatewayUDP(t, func(req testRequest) bool {
		req.send(&knxnet.ConnRes{Status: knxnet.ErrConnectionInUse})
		return true
	})

	_, err := NewTunnel(used.address, knxnet.TunnelLayerData, config)
	if !errors.Is(err, knxnet.ErrCode(knxnet.ErrConnectionInUse)) {
		t.Errorf("Got error %v, want %v", err, knxnet.ErrCode(knxnet.ErrConnectionInUse))
	}
}

// Older gateways ignore the requested address. The channel must be released then.
func TestTunnel_OtherIndividualAddr(t *testing.T) {
	config := TunnelConfig{IndividualAddr: cemi.NewIndividualAddr3(1, 1, 250)}

	for name, newGateway := range map[string]func(*testing.T, func(testRequest) bool) *testGateway{
		"UDP": newTestGatewayUDP,
		"TCP": newTestGatewayTCP,
	} {
		t.Run(name, func(t *testing.T) {
			gw := newGateway(t, nil)
			config.UseTCP = name == "TCP"

			tunnel, err := NewTunnel(gw.address, knxnet.TunnelLayerData, config)
			if !errors.Is(err, ErrOtherIndividualAddr) {
				t.Errorf("Got error %v, want %v", err, ErrOtherIndividualAddr)
			}

			if err == nil {
				tunnel.Close()
				return
			}

			waitUntil(t, "disconnect request", func() bool { return len(gw.find(knxnet.DiscReqService)) == 1 })

			if req := gw.find(knxnet.DiscReqService)[0]; req.channel != 1 {
				t.Errorf("Got disconnect request for channel %d, want 1", req.channel)
			}
		})
	}
}
