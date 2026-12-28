// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"net"
	"testing"
	"time"
)

// dialTestTCP connects a tunnel socket to a local server that sends the given data and then keeps
// the connection open.
func dialTestTCP(t *testing.T, data []byte) *TunnelSocket {
	t.Helper()

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	sock, err := DialTunnelTCP(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = sock.Close() })

	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	if _, err := conn.Write(data); err != nil {
		t.Fatal(err)
	}

	return sock
}

func TestTunnelSocketTCP_InvalidLength(t *testing.T) {
	for totalLen := range byte(6) {
		sock := dialTestTCP(t, []byte{6, 16, 2, 6, 0, totalLen})

		select {
		case msg, open := <-sock.Inbound():
			if open {
				t.Errorf("Length %d: unexpected message %v", totalLen, msg)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("Length %d: receiver did not terminate", totalLen)
		}
	}
}

func TestTunnelSocketTCP_Frames(t *testing.T) {
	data := append(
		AllocAndPack(&DiscRes{Channel: 1}),
		AllocAndPack(&DiscRes{Channel: 2})...,
	)
	sock := dialTestTCP(t, data)

	for want := uint8(1); want <= 2; want++ {
		select {
		case msg := <-sock.Inbound():
			res, ok := msg.(*DiscRes)
			if !ok || res.Channel != want {
				t.Fatalf("Got %v, want DiscRes for channel %d", msg, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("No message for channel %d", want)
		}
	}
}

// listenTestUDP opens a local UDP socket. Port 0 selects a free port.
func listenTestUDP(t *testing.T, port int) *net.UDPConn {
	t.Helper()

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

func dialTestUDP(t *testing.T, address string) *TunnelSocket {
	t.Helper()

	sock, err := DialTunnelUDP(address)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = sock.Close() })

	return sock
}

func sendTestUDP(t *testing.T, conn *net.UDPConn, data []byte, sock Socket) {
	t.Helper()

	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: sock.LocalAddr().(*net.UDPAddr).Port}
	if _, err := conn.WriteToUDP(data, addr); err != nil {
		t.Fatal(err)
	}
}

// expectDiscRes waits for a message to make sure that the receiver is still alive.
func expectDiscRes(t *testing.T, sock Socket) {
	t.Helper()

	select {
	case msg, open := <-sock.Inbound():
		if _, ok := msg.(*DiscRes); !ok {
			t.Errorf("Got message %v (open: %t), want DiscRes", msg, open)
		}
	case <-time.After(5 * time.Second):
		t.Error("No message received")
	}
}

// The receiver must terminate, even if nobody reads its messages.
func TestSocket_CloseWithoutReader(t *testing.T) {
	data := AllocAndPack(&DiscRes{Channel: 1})

	check := func(t *testing.T, sock Socket) {
		t.Helper()

		// Let the receiver block.
		time.Sleep(100 * time.Millisecond)

		if err := sock.Close(); err != nil {
			t.Fatal(err)
		}

		time.Sleep(100 * time.Millisecond)

		// A blocked receiver would deliver the message now.
		select {
		case msg, open := <-sock.Inbound():
			if open {
				t.Errorf("Receiver is still active and delivered %v", msg)
			}
		case <-time.After(5 * time.Second):
			t.Error("Receiver did not terminate")
		}

		// Closing again must not panic.
		_ = sock.Close()
	}

	t.Run("UDP", func(t *testing.T) {
		server := listenTestUDP(t, 0)
		sock := dialTestUDP(t, server.LocalAddr().String())
		sendTestUDP(t, server, data, sock)
		check(t, sock)
	})

	t.Run("TCP", func(t *testing.T) {
		check(t, dialTestTCP(t, data))
	})

	t.Run("router", func(t *testing.T) {
		sock, err := ListenRouter("239.255.77.77:0")
		if err != nil {
			t.Skipf("Multicast is not available: %v", err)
		}

		sendTestUDP(t, listenTestUDP(t, 0), data, sock)
		check(t, sock)
	})
}

// Large datagrams must not terminate the receiver. On Windows, they used to be a read error.
func TestSocket_LargeDatagram(t *testing.T) {
	server := listenTestUDP(t, 0)
	sock := dialTestUDP(t, server.LocalAddr().String())

	sendTestUDP(t, server, make([]byte, 9000), sock)
	sendTestUDP(t, server, AllocAndPack(&DiscRes{}), sock)
	expectDiscRes(t, sock)
}

// The gateway may be unavailable for some time, which causes ICMP "port unreachable" messages.
func TestSocket_PortUnreachable(t *testing.T) {
	server := listenTestUDP(t, 0)
	addr := server.LocalAddr().(*net.UDPAddr)
	_ = server.Close()

	sock := dialTestUDP(t, addr.String())

	for range 3 {
		// Sending can report the error as well.
		_ = sock.Send(&DiscRes{})

		time.Sleep(20 * time.Millisecond)
	}

	server = listenTestUDP(t, addr.Port)
	sendTestUDP(t, server, AllocAndPack(&DiscRes{}), sock)
	expectDiscRes(t, sock)
}

// The local address is sent to the gateway if TunnelConfig.SendLocalAddress is set.
func TestTunnelSocketUDP_Addresses(t *testing.T) {
	server := listenTestUDP(t, 0)
	sock := dialTestUDP(t, server.LocalAddr().String())

	info, err := HostInfoFromAddress(sock.LocalAddr())
	if err != nil {
		t.Fatal(err)
	}

	if info.Address != (Address{127, 0, 0, 1}) || info.Protocol != UDP4 {
		t.Errorf("Unexpected local address: %+v", info)
	}

	if sock.RemoteAddr().String() != server.LocalAddr().String() {
		t.Errorf("Got remote address %v, want %v", sock.RemoteAddr(), server.LocalAddr())
	}
}
