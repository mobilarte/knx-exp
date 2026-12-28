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
