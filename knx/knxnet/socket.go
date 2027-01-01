// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/mobilarte/knx-exp/knx/util"
	"golang.org/x/net/ipv4"
)

// A Socket is a socket, duh.
type Socket interface {
	Send(payload ServicePackable) error
	Inbound() <-chan Service
	Close() error
	LocalAddr() net.Addr
}

// Largest possible UDP datagram. On Windows, reading a datagram that exceeds the buffer is an error.
const maxDatagramSize = 65535

// closer tells the worker of a socket to terminate, even if nobody reads its inbound channel.
type closer struct {
	done chan struct{}
	once sync.Once
}

func newCloser() *closer {
	return &closer{done: make(chan struct{})}
}

func (c *closer) close() {
	c.once.Do(func() { close(c.done) })
}

// TunnelSocket is a UDP or TCP socket for KNXnet/IP packet exchange.
type TunnelSocket struct {
	conn net.Conn

	// Address of the server, only set for UDP.
	remote *net.UDPAddr

	inbound <-chan Service
	closer  *closer
}

// DialTunnelUDP creates a new Socket which can used to exchange KNXnet/IP packets with a single
// server through UDP. Packets from all ports of the server are accepted, as its data endpoint can
// differ from the given control endpoint.
func DialTunnelUDP(address string) (*TunnelSocket, error) {
	addr, err := net.ResolveUDPAddr("udp4", address)
	if err != nil {
		return nil, err
	}

	if addr.IP.IsMulticast() {
		return nil, fmt.Errorf("cannot tunnel to multicast address")
	}

	// A connected socket only receives packets from a single port. It is used to find the local
	// address for reaching the server.
	probe, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		return nil, err
	}

	local := &net.UDPAddr{IP: probe.LocalAddr().(*net.UDPAddr).IP}
	addr = probe.RemoteAddr().(*net.UDPAddr)
	_ = probe.Close()

	conn, err := net.ListenUDP("udp4", local)
	if err != nil {
		return nil, err
	}

	inbound := make(chan Service)
	closer := newCloser()

	go serveUDPSocket(conn, addr.IP, inbound, closer.done)

	return &TunnelSocket{conn, addr, inbound, closer}, nil
}

// DialTunnelTCP creates a new Socket which can used to exchange KNXnet/IP packets with a single
// endpoint through TCP.
func DialTunnelTCP(address string) (*TunnelSocket, error) {
	return dialTunnelTCP(context.Background(), address)
}

func dialTunnelTCP(ctx context.Context, address string) (*TunnelSocket, error) {
	addr, err := net.ResolveTCPAddr("tcp4", address)
	if err != nil {
		return nil, err
	}

	if addr.IP.IsMulticast() {
		return nil, fmt.Errorf("cannot tunnel to multicast address")
	}

	dialer := net.Dialer{}

	conn, err := dialer.DialContext(ctx, "tcp4", addr.String())
	if err != nil {
		return nil, err
	}

	inbound := make(chan Service)
	closer := newCloser()

	go serveTCPSocket(conn, inbound, closer.done)

	return &TunnelSocket{conn, nil, inbound, closer}, nil
}

// Send transmits a KNXnet/IP packet.
func (sock *TunnelSocket) Send(payload ServicePackable) error {
	return sock.SendTo(payload, nil)
}

// SendTo transmits a KNXnet/IP packet to another endpoint of the server. If the address is nil, or if
// the socket uses TCP, this is the same as Send.
func (sock *TunnelSocket) SendTo(payload ServicePackable, addr *net.UDPAddr) error {
	buffer := make([]byte, Size(payload))
	Pack(buffer, payload)

	if addr == nil {
		addr = sock.remote
	}

	// Transmission of the buffer contents.
	var err error
	if conn, ok := sock.conn.(*net.UDPConn); ok {
		_, err = conn.WriteToUDP(buffer, addr)
	} else {
		_, err = sock.conn.Write(buffer)
	}

	return err
}

// RemoteAddr returns the address of the server.
func (sock *TunnelSocket) RemoteAddr() net.Addr {
	if sock.remote != nil {
		return sock.remote
	}

	return sock.conn.RemoteAddr()
}

// Inbound provides a channel from which you can retrieve incoming packets.
func (sock *TunnelSocket) Inbound() <-chan Service {
	return sock.inbound
}

// Close shuts the socket down. This will indirectly terminate the associated workers.
func (sock *TunnelSocket) Close() error {
	sock.closer.close()

	return sock.conn.Close()
}

// LocalAddr returns the local address.
func (sock *TunnelSocket) LocalAddr() net.Addr {
	return sock.conn.LocalAddr()
}

// RouterSocket is a UDP socket for KNXnet/IP packet exchange.
type RouterSocket struct {
	conn    *net.UDPConn
	addr    *net.UDPAddr
	inbound <-chan Service
	closer  *closer
}

// ListenRouter creates a new Socket which can be used to exchange KNXnet/IP packets with
// multiple endpoints.
func ListenRouter(multicastAddress string) (*RouterSocket, error) {
	return ListenRouterOnInterface(nil, multicastAddress, false)
}

// ListenRouterOnInterface creates a new Socket which can be used to exchange KNXnet/IP packets with
// multiple endpoints. The interface is used to send or listen for KNXNet/IP packets. If the
// interface is nil, the system-assigned multicast interface is used.
func ListenRouterOnInterface(ifi *net.Interface, multicastAddress string,
	multicastLoopbackEnabled bool) (*RouterSocket, error) {
	addr, err := net.ResolveUDPAddr("udp4", multicastAddress)
	if err != nil {
		return nil, err
	}

	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return nil, err
	}

	pc := ipv4.NewPacketConn(conn)

	if err := pc.JoinGroup(ifi, addr); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if ifi != nil {
		if err := pc.SetMulticastInterface(ifi); err != nil {
			util.Log(conn, "SetMulticastInterface error: %v", err)
		}
	}

	// Just for logging purposes.
	if loopOn, err := pc.MulticastLoopback(); err == nil {
		util.Log(conn, "MulticastLoopback status: %v", loopOn)
	}
	// Setup interface with Multicast Loopback enabled if desired.
	if err := pc.SetMulticastLoopback(multicastLoopbackEnabled); err != nil {
		util.Log(conn, "SetMulticastLoopback error: %v", err)
	} else {
		util.Log(conn, "MulticastLoopbackEnabled: %t", multicastLoopbackEnabled)
	}

	_ = conn.SetDeadline(time.Time{})

	inbound := make(chan Service)
	closer := newCloser()

	go serveUDPSocket(conn, nil, inbound, closer.done)

	return &RouterSocket{conn, addr, inbound, closer}, nil
}

// Addr returns the multicast destination address.
func (sock *RouterSocket) Addr() *net.UDPAddr {
	return sock.addr
}

// Send transmits a KNXnet/IP packet.
func (sock *RouterSocket) Send(payload ServicePackable) error {
	buffer := make([]byte, Size(payload))
	Pack(buffer, payload)

	// Transmission of the buffer contents
	_, err := sock.conn.WriteToUDP(buffer, sock.addr)

	return err
}

// Inbound provides a channel from which you can retrieve incoming packets.
func (sock *RouterSocket) Inbound() <-chan Service {
	return sock.inbound
}

// Close shuts the socket down. This will indirectly terminate the associated workers.
func (sock *RouterSocket) Close() error {
	sock.closer.close()

	return sock.conn.Close()
}

// LocalAddr returns the local UDP address.
func (sock *RouterSocket) LocalAddr() net.Addr {
	return sock.conn.LocalAddr()
}

// deliver passes the payload to the reader of the inbound channel. It returns false if the socket has
// been closed before.
func deliver(inbound chan<- Service, done <-chan struct{}, payload Service) bool {
	select {
	case inbound <- payload:
		return true
	case <-done:
		return false
	}
}

// isTransientError checks if reading from a UDP socket can continue. The system reports ICMP
// messages, such as "port unreachable", as an error of a later operation. They only concern a
// datagram that has been sent before, and the receiver may become available again.
func isTransientError(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}

	if runtime.GOOS == "windows" {
		const (
			wsaENetReset  syscall.Errno = 10052
			wsaEConnReset syscall.Errno = 10054
		)

		return errno == wsaENetReset || errno == wsaEConnReset
	}

	switch errno {
	case syscall.ECONNREFUSED, syscall.ECONNRESET, syscall.EHOSTUNREACH, syscall.ENETUNREACH:
		return true
	default:
		return false
	}
}

// serveUDPSocket is the receiver worker for a UDP socket. If an IP address is given, packets from
// other addresses are discarded.
func serveUDPSocket(conn *net.UDPConn, ip net.IP, inbound chan<- Service, done <-chan struct{}) {
	util.Log(conn, "Started worker")
	defer util.Log(conn, "Worker exited")

	// A closed inbound channel indicates to its readers that the worker has terminated.
	defer close(inbound)

	buffer := make([]byte, maxDatagramSize)

	for {
		len, sender, err := conn.ReadFromUDP(buffer)
		if err != nil {
			util.Log(conn, "Error during ReadFromUDP: %v", err)

			if isTransientError(err) {
				continue
			}

			return
		}

		// Discard empty frames, but log.
		if len == 0 {
			util.Log(conn, "Empty frame discarded")
			continue
		}

		// Validate sender origin if necessary.
		if ip != nil && !ip.Equal(sender.IP) {
			util.Log(conn, "Origin validation failed: %v != %v", ip, sender)
			continue
		}

		var payload Service

		_, err = Unpack(buffer[:len], &payload)
		if err != nil {
			util.Log(conn, "Error during Unpack: %v", err)
			continue
		}

		if !deliver(inbound, done, payload) {
			return
		}
	}
}

// serveTCPSocket is the receiver worker for a TCP socket.
func serveTCPSocket(conn net.Conn, inbound chan<- Service, done <-chan struct{}) {
	util.Log(conn, "Started worker")
	defer util.Log(conn, "Worker exited")

	// A closed inbound channel indicates to its readers that the worker has terminated.
	defer close(inbound)

	connBuffer := bufio.NewReader(conn)

	for {
		header, err := connBuffer.Peek(headerSize)
		if err != nil {
			util.Log(conn, "Error during peeking header: %v", err)
			return
		}

		var (
			serviceID ServiceID
			totalLen  uint16
		)

		_, err = UnpackHeader(header, &serviceID, &totalLen)
		if err != nil {
			util.Log(conn, "Error during header inspection: %v", err)
			return
		}

		// The total length includes the header. Anything shorter is malformed and there is no way
		// to find the start of the next frame.
		if int(totalLen) < len(header) {
			util.Log(conn, "Invalid total length in header: %d", totalLen)
			return
		}

		buffer := make([]byte, totalLen)

		_, err = io.ReadFull(connBuffer, buffer)
		if err != nil {
			util.Log(conn, "Error during ReadFull: %v", err)
			return
		}

		var payload Service

		_, err = Unpack(buffer, &payload)
		if err != nil {
			util.Log(conn, "Error during Unpack: %v", err)
			continue
		}

		if !deliver(inbound, done, payload) {
			return
		}
	}
}
