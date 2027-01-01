// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/knxnet"
	"github.com/mobilarte/knx-exp/knx/util"
)

// TunnelConfig allows you to configure the tunnel client's behavior. The defaults follow the KNX
// specifications 03_08_02 Core and 03_08_04 Tunnelling. Zero values select the default.
type TunnelConfig struct {
	// ResendInterval is the time to wait for the confirmation of a message. Afterwards, it is sent
	// once more. If there is still no confirmation, the tunnel reconnects. It is also the pause before
	// repeating other requests that the gateway has rejected.
	ResendInterval time.Duration

	// HeartbeatInterval specifies the time interval which triggers a heartbeat check. Gateways end
	// connections after 120 seconds without a check.
	HeartbeatInterval time.Duration

	// ResponseTimeout specifies how long to wait for the response to a connection request or to a
	// heartbeat check. The tunnel reconnects after four failed checks in a row.
	ResponseTimeout time.Duration

	// ReconnectTimeout limits the time for reconnecting to the gateway after the connection has been
	// lost. If it is reached, the tunnel terminates. A negative value means that there is no limit.
	// The tunnel also terminates if the gateway refuses the new connection, unless the reason is
	// temporary: no free connection, no contact to the KNX bus, or the requested individual address is
	// still in use.
	ReconnectTimeout time.Duration

	// SendLocalAddress specifies if local address should be sent on connection request.
	SendLocalAddress bool

	// UseTCP configures whether to connect to the gateway using TCP.
	UseTCP bool

	// Secure encrypts the connection with KNX IP Secure, if it is not nil. This always uses TCP. Keep the
	// credentials out of the source code. Set IndividualAddr to the address of the tunnel that belongs to
	// the user, as the gateway may assign another one otherwise.
	Secure *knxnet.SecureConfig

	// DataSecure encrypts the telegrams to secure group addresses with KNX Data Secure, if it is not nil. It
	// requires IndividualAddr, and is independent of Secure.
	DataSecure *DataSecureConfig

	// IndividualAddr requests a specific individual address for the tunnel. It must be one of the
	// tunnelling addresses of the gateway, which has to support version 2 of the tunnelling service.
	// Older gateways may refuse the request, not respond, or assign another address. In the last case,
	// the connection is closed and NewTunnel returns ErrOtherIndividualAddr. If it is zero, the gateway
	// selects a free address.
	IndividualAddr cemi.IndividualAddr
}

// DefaultTunnelConfig is a good default configuration for a Tunnel client.
var DefaultTunnelConfig = TunnelConfig{
	ResendInterval:    1 * time.Second,
	HeartbeatInterval: 60 * time.Second,
	ResponseTimeout:   10 * time.Second,
	// Gateways need up to this time to release the channel of a connection that has been lost.
	ReconnectTimeout: 120 * time.Second,
	SendLocalAddress: false,
	UseTCP:           false,
}

const (
	// Number of times a message is sent without being confirmed before the connection is terminated.
	maxRequestAttempts = 2

	// Number of heartbeat checks that have to fail in a row before the connection is terminated.
	maxHeartbeatAttempts = 4
)

// Maximum number of tunnel responses that can wait for a sender.
const ackBufferSize = 16

// tunnelLink is a single connection to the gateway. Every reconnect creates a new one, so that late
// packets of an old connection cannot be mistaken for those of the current one.
type tunnelLink struct {
	sock    knxnet.Socket
	channel uint8
	control knxnet.HostInfo

	// Individual address that the gateway has assigned.
	addr cemi.IndividualAddr

	// Data endpoint of the gateway. If it is nil, the control endpoint is used.
	data *net.UDPAddr

	// Sequence number of the next outgoing request, protected by Tunnel.seqMu.
	seqNumber uint8

	// Responses for the sender and for the heartbeat worker.
	ack   chan *knxnet.TunnelRes
	state chan knxnet.ErrCode

	// Responses for the sender of a feature request.
	features    chan *knxnet.TunnelFeatureRes
	description chan *knxnet.DescriptionRes

	// The gateway has reported that it supports features, protected by Tunnel.featureMu.
	hasFeatures bool

	// Tells the server routine that a sender can no longer use the connection.
	failed chan struct{}

	// Closed when the connection is no longer in use.
	down chan struct{}
}

func newTunnelLink(sock knxnet.Socket, channel uint8, control knxnet.HostInfo) *tunnelLink {
	return &tunnelLink{
		sock:    sock,
		channel: channel,
		control: control,
		ack:     make(chan *knxnet.TunnelRes, ackBufferSize),
		state:   make(chan knxnet.ErrCode, 1),
		failed:  make(chan struct{}, 1),
		down:    make(chan struct{}),

		features:    make(chan *knxnet.TunnelFeatureRes, featureBufferSize),
		description: make(chan *knxnet.DescriptionRes, 1),
	}
}

// endpointSocket is a socket that can send to several endpoints of the gateway.
type endpointSocket interface {
	SendTo(payload knxnet.ServicePackable, addr *net.UDPAddr) error
	RemoteAddr() net.Addr
}

// setDataEndpoint selects the endpoint for tunnel requests and responses.
func (link *tunnelLink) setDataEndpoint(info knxnet.HostInfo) {
	sock, ok := link.sock.(endpointSocket)
	if !ok {
		return
	}

	remote, ok := sock.RemoteAddr().(*net.UDPAddr)
	if !ok || info.Protocol != knxnet.UDP4 || info.Port == 0 || int(info.Port) == remote.Port {
		return
	}

	// If the addresses differ, there is probably a NAT router in between. The port is then only valid
	// in the network of the gateway.
	ip := net.IP(info.Address[:])
	if !ip.Equal(remote.IP) {
		util.Log(link, "Ignoring data endpoint %v:%d of gateway %v", ip, info.Port, remote)
		return
	}

	link.data = &net.UDPAddr{IP: remote.IP, Port: int(info.Port)}
}

// sendData sends the payload to the data endpoint of the gateway.
func (link *tunnelLink) sendData(payload knxnet.ServicePackable) error {
	if link.data != nil {
		return link.sock.(endpointSocket).SendTo(payload, link.data)
	}

	return link.sock.Send(payload)
}

// sendError replaces errors that are caused by the end of the connection.
func (link *tunnelLink) sendError(err error) error {
	select {
	case <-link.down:
		return ErrConnectionLost
	default:
		return err
	}
}

// confirm checks if the response belongs to the pending request. If so, it returns true and the
// result of the request.
func (link *tunnelLink) confirm(res *knxnet.TunnelRes) (bool, error) {
	// Ignore mismatching sequence numbers.
	if res.SeqNumber != link.seqNumber {
		return false, nil
	}

	// Check if the response confirms the tunnel request.
	if res.Status != 0 {
		return true, fmt.Errorf("tunnel request has been rejected: %w", res.Status)
	}

	// Gateway has received the request, therefore we can increase on our side.
	link.seqNumber++

	return true, nil
}

// waitAck waits for the response to the pending request.
func (link *tunnelLink) waitAck(duration time.Duration) error {
	timeout := time.After(duration)

	for {
		select {
		case <-timeout:
			return ErrResponseTimeout

		case res := <-link.ack:
			if done, err := link.confirm(res); done {
				return err
			}

		// The connection has ended. The response may have arrived just before.
		case <-link.down:
			for len(link.ack) > 0 {
				if done, err := link.confirm(<-link.ack); done {
					return err
				}
			}

			return ErrConnectionLost
		}
	}
}

// A Tunnel provides methods to communicate with a KNXnet/IP gateway.
type Tunnel struct {
	address string
	layer   knxnet.TunnelLayer
	config  TunnelConfig

	// Encrypts and decrypts telegrams to secure group addresses. It is nil if there are none.
	dataSecure *dataSecure

	// Current connection. It is nil while reconnecting; up is closed when there is a new one.
	linkMu sync.Mutex
	link   *tunnelLink
	up     chan struct{}

	// Individual address of the current or last connection, protected by linkMu.
	addr cemi.IndividualAddr

	// Only one request may be sent at a time.
	seqMu sync.Mutex

	// Only one feature request may be pending at a time. It is locked before seqMu.
	featureMu sync.Mutex

	// Enable the feature information after reconnecting, protected by featureMu.
	restoreInfo bool

	// Incoming requests
	inbound     chan cemi.Message
	featureInfo chan knxnet.TunnelFeatureInfo

	// Goroutine controller
	cancel context.CancelFunc
	ended  chan struct{}
}

// NewTunnel establishes a connection to a gateway. You can pass a zero initialized ClientConfig;
// the function will take care of filling in the default values.
//
// If the connection is lost, the tunnel tries to reconnect for the duration of
// TunnelConfig.ReconnectTimeout. If this fails, the tunnel terminates and closes its inbound channel.
// The caller then has to create a new tunnel.
func NewTunnel(gatewayAddr string, layer knxnet.TunnelLayer, config TunnelConfig) (*Tunnel, error) {
	// The gateway would replace the source address, which is part of the encryption.
	if config.DataSecure != nil && config.IndividualAddr == 0 {
		return nil, errors.New("KNX Data Secure requires TunnelConfig.IndividualAddr")
	}

	secure, err := newDataSecure(config.DataSecure, config.IndividualAddr, time.Now())
	if err != nil {
		return nil, err
	}

	client := &Tunnel{
		address: gatewayAddr,
		layer:   layer,
		config:  checkTunnelConfig(config),

		dataSecure: secure,

		inbound: make(chan cemi.Message, inboundBufferSize),
		ended:   make(chan struct{}),

		featureInfo: make(chan knxnet.TunnelFeatureInfo, inboundBufferSize),
	}

	// Connect to the gateway.
	link, err := client.connect(context.Background())
	if err != nil {
		return nil, err
	}

	client.link = link
	client.addr = link.addr

	ctx, cancel := context.WithCancel(context.Background())
	client.cancel = cancel

	go client.serve(ctx, link)

	return client, nil
}

// Close will terminate the connection and wait for the server routine to exit. Although a
// disconnect request is sent, it does not wait for a disconnect response.
func (conn *Tunnel) Close() {
	conn.cancel()
	<-conn.ended
}

// Inbound retrieves the channel which transmits incoming data. The channel is closed when
// the tunnel is closed, or when the connection is lost and reconnecting fails.
//
// With TunnelConfig.DataSecure, indications for secure group addresses are already decrypted and verified.
// Confirmations of sent telegrams stay encrypted.
func (conn *Tunnel) Inbound() <-chan cemi.Message {
	return conn.inbound
}

// IndividualAddr returns the individual address that the gateway has assigned to the tunnel. It can
// change when the tunnel reconnects; until then, the last one is returned. It is zero if the gateway
// did not report an address.
func (conn *Tunnel) IndividualAddr() cemi.IndividualAddr {
	conn.linkMu.Lock()
	defer conn.linkMu.Unlock()

	return conn.addr
}

// Send relays a tunnel request to the gateway with the given contents. While the tunnel is
// reconnecting, it waits for the new connection, but not longer than TunnelConfig.ResponseTimeout.
//
// If the gateway does not confirm the message, Send repeats it once. If it then returns an error, such
// as ErrConnectionLost or ErrResponseTimeout, the message may have arrived nevertheless. The tunnel
// does not repeat it after reconnecting.
func (conn *Tunnel) Send(data cemi.Message) error {
	if err := checkMessage(data); err != nil {
		return err
	}

	return conn.requestTunnel(data)
}

// GroupTunnel is a Tunnel that provides only a group communication interface.
type GroupTunnel struct {
	*Tunnel
	inbound chan GroupEvent
}

// NewGroupTunnel creates a new Tunnel for group communication.
func NewGroupTunnel(gatewayAddr string, config TunnelConfig) (gt GroupTunnel, err error) {
	gt.Tunnel, err = NewTunnel(gatewayAddr, knxnet.TunnelLayerData, config)
	if err == nil {
		gt.inbound = make(chan GroupEvent, inboundBufferSize)
		go serveGroupInbound(gt.Tunnel.Inbound(), gt.inbound)
	}

	return
}

// Send a group communication.
func (gt *GroupTunnel) Send(event GroupEvent) error {
	if err := checkGroupEvent(event); err != nil {
		return err
	}

	return gt.Tunnel.Send(&cemi.LDataReq{LData: buildGroupOutbound(event)})
}

// Inbound returns the channel on which group communication can be received.
func (gt *GroupTunnel) Inbound() <-chan GroupEvent {
	return gt.inbound
}

// checkTunnelConfig makes sure that the configuration is actually usable.
func checkTunnelConfig(config TunnelConfig) TunnelConfig {
	if config.ResendInterval <= 0 {
		config.ResendInterval = DefaultTunnelConfig.ResendInterval
	}

	if config.HeartbeatInterval <= 0 {
		config.HeartbeatInterval = DefaultTunnelConfig.HeartbeatInterval
	}

	if config.ResponseTimeout <= 0 {
		config.ResponseTimeout = DefaultTunnelConfig.ResponseTimeout
	}

	if config.ReconnectTimeout == 0 {
		config.ReconnectTimeout = DefaultTunnelConfig.ReconnectTimeout
	}

	if config.Secure != nil {
		// The caller may change the original.
		secure := *config.Secure
		config.Secure = &secure

		// 03_08_09 KNX IP Secure v01.01.02 AS.pdf
		// 2.2.3.3 Defending against replay attacks
		config.UseTCP = true
	}

	return config
}

// ErrResponseTimeout is returned if the gateway did not respond in time.
var ErrResponseTimeout = errors.New("response timeout reached")

// ErrConnectionLost is returned if the connection ended before the gateway confirmed the request.
var ErrConnectionLost = errors.New("connection to the gateway has been lost")

// ErrOtherIndividualAddr is returned if the gateway did not assign the individual address that has been
// requested with TunnelConfig.IndividualAddr.
var ErrOtherIndividualAddr = errors.New("gateway did not assign the requested individual address")

func (conn *Tunnel) hostInfo(sock knxnet.Socket) (knxnet.HostInfo, error) {
	addr := sock.LocalAddr()
	if conn.config.SendLocalAddress && !conn.config.UseTCP {
		return knxnet.HostInfoFromAddress(addr)
	} else {
		switch addr.Network() {
		case "udp":
			return knxnet.HostInfo{Protocol: knxnet.UDP4}, nil
		case "tcp":
			return knxnet.HostInfo{Protocol: knxnet.TCP4}, nil
		default:
			return knxnet.HostInfo{}, fmt.Errorf("unknown socket address network %s", addr.Network())
		}
	}
}

// setLink publishes a new connection to the senders.
func (conn *Tunnel) setLink(link *tunnelLink) {
	conn.linkMu.Lock()
	defer conn.linkMu.Unlock()

	conn.link = link
	conn.addr = link.addr
	close(conn.up)
}

// dropLink makes senders wait for the next connection.
func (conn *Tunnel) dropLink(link *tunnelLink) {
	conn.linkMu.Lock()
	defer conn.linkMu.Unlock()

	if conn.link == link {
		conn.link = nil
		conn.up = make(chan struct{})
	}
}

// failLink requests a new connection, because the sequence number or the stream is in doubt. No other
// message may be sent through the current one.
func (conn *Tunnel) failLink(link *tunnelLink) {
	conn.dropLink(link)

	select {
	case link.failed <- struct{}{}:
	default:
	}
}

// waitLink returns the current connection. While reconnecting, it waits for the new one.
func (conn *Tunnel) waitLink() (*tunnelLink, error) {
	timeout := time.After(conn.config.ResponseTimeout)

	for {
		conn.linkMu.Lock()
		link, up := conn.link, conn.up
		conn.linkMu.Unlock()

		if link != nil {
			return link, nil
		}

		select {
		case <-up:
		case <-conn.ended:
			return nil, errTunnelClosed
		case <-timeout:
			return nil, ErrResponseTimeout
		}
	}
}

// dial opens a socket. It returns early if the context is done, as resolving the address or
// connecting through TCP can take long.
func (conn *Tunnel) dial(ctx context.Context) (knxnet.Socket, error) {
	type result struct {
		sock knxnet.Socket
		err  error
	}

	results := make(chan result, 1)

	go func() {
		sock, err := conn.dialSocket(ctx)
		results <- result{sock, err}
	}()

	select {
	case res := <-results:
		if res.err != nil && ctx.Err() != nil {
			return nil, contextError(ctx)
		}

		return res.sock, res.err

	case <-ctx.Done():
		// Nobody will use the socket any more.
		go func() {
			if res := <-results; res.err == nil {
				_ = res.sock.Close()
			}
		}()

		return nil, contextError(ctx)
	}
}

// dialSocket opens the kind of socket that has been configured.
func (conn *Tunnel) dialSocket(ctx context.Context) (knxnet.Socket, error) {
	var (
		sock knxnet.Socket
		err  error
	)

	switch {
	case conn.config.Secure != nil:
		sock, err = knxnet.DialTunnelSecure(ctx, conn.address, *conn.config.Secure)
	case conn.config.UseTCP:
		sock, err = knxnet.DialTunnelTCP(conn.address)
	default:
		sock, err = knxnet.DialTunnelUDP(conn.address)
	}

	// The interface would not be nil, as it contains a type.
	if err != nil {
		return nil, err
	}

	return sock, nil
}

// connect opens a socket and establishes a connection within the response timeout.
func (conn *Tunnel) connect(ctx context.Context) (*tunnelLink, error) {
	ctx, cancel := context.WithTimeout(ctx, conn.config.ResponseTimeout)
	defer cancel()

	sock, err := conn.dial(ctx)
	if err != nil {
		return nil, err
	}

	link, err := conn.requestConn(ctx, sock)
	if err != nil {
		_ = sock.Close()
		return nil, err
	}

	return link, nil
}

// isTemporary checks if a gateway may accept the connection later. After a connection loss, the
// requested individual address stays in use until the gateway has released the old channel.
func isTemporary(code knxnet.ErrCode) bool {
	return code == knxnet.ErrKNXConnection || code == knxnet.ErrConnectionInUse
}

// reconnect tries to establish a new connection until the reconnect timeout is reached or the
// gateway denies the connection for a reason that is not temporary.
func (conn *Tunnel) reconnect(ctx context.Context) (*tunnelLink, error) {
	if conn.config.ReconnectTimeout > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, conn.config.ReconnectTimeout)
		defer cancel()
	}

	for {
		link, err := conn.connect(ctx)
		if err == nil {
			return link, nil
		}

		if code, denied := errors.AsType[knxnet.ErrCode](err); denied && !isTemporary(code) {
			return nil, err
		}

		// The password has probably been changed.
		if errors.Is(err, knxnet.SessionAuthenticationFailed) {
			return nil, err
		}

		if !sleep(ctx, conn.config.ResendInterval) {
			return nil, err
		}

		util.Log(conn, "Error while reconnecting, trying again: %v", err)
	}
}

// sleep returns false if the context is done before the duration has elapsed.
func sleep(ctx context.Context, duration time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(duration):
		return true
	}
}

// drain discards all queued values. The caller must be the only reader of the channel.
func drain[T any](queue <-chan T) {
	for len(queue) > 0 {
		<-queue
	}
}

// contextError translates the reason why the context is done.
func contextError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrResponseTimeout
	}

	return errTunnelClosed
}

// requestConn sends a connection request through the socket and waits until the context is done, the
// configured response timeout is reached or a response is received. The request is only repeated if
// the gateway is busy. Otherwise, a slow gateway could reserve several channels.
func (conn *Tunnel) requestConn(ctx context.Context, sock knxnet.Socket) (*tunnelLink, error) {
	ctx, cancel := context.WithTimeout(ctx, conn.config.ResponseTimeout)
	defer cancel()

	control, err := conn.hostInfo(sock)
	if err != nil {
		return nil, err
	}

	req := &knxnet.ConnReq{
		Layer:   conn.layer,
		Control: control,
		Tunnel:  control,

		IndividualAddr: conn.config.IndividualAddr,
	}

	// Send the initial request.
	err = sock.Send(req)
	if err != nil {
		return nil, err
	}

	// Triggers the next request if the gateway is busy.
	var retry <-chan time.Time

	// Cycle until a request gets a response.
	for {
		select {
		// Timeout reached or termination requested.
		case <-ctx.Done():
			return nil, contextError(ctx)

		// The gateway may have a free channel now.
		case <-retry:
			err = sock.Send(req)
			if err != nil {
				return nil, err
			}

		// A message has been received or the channel has been closed.
		case msg, open := <-sock.Inbound():
			if !open {
				return nil, errInboundClosed
			}

			// We're only interested in connection responses.
			if res, ok := msg.(*knxnet.ConnRes); ok {
				switch res.Status {
				// Connection has been established.
				case knxnet.NoError:
					link := newTunnelLink(sock, res.Channel, control)
					link.addr = res.IndividualAddr
					link.setDataEndpoint(res.Control)

					if req.IndividualAddr != 0 && link.addr != req.IndividualAddr {
						conn.requestDisc(link)

						return nil, fmt.Errorf("%w: requested %v, got %v",
							ErrOtherIndividualAddr, req.IndividualAddr, link.addr)
					}

					return link, nil

				// The gateway is busy, but we don't stop yet.
				case knxnet.ErrNoMoreConnections, knxnet.ErrNoMoreUniqueConnections:
					retry = time.After(conn.config.ResendInterval)

				// Connection request has been denied.
				default:
					return nil, res.Status
				}
			}
		}
	}
}

// requestConnState sends a connection state request to the gateway and waits until it has received a
// response, the response timeout is reached or the context is done.
func (conn *Tunnel) requestConnState(ctx context.Context, link *tunnelLink) (knxnet.ErrCode, error) {
	ctx, cancel := context.WithTimeout(ctx, conn.config.ResponseTimeout)
	defer cancel()

	// Discard a late response to an earlier request.
	drain(link.state)

	req := &knxnet.ConnStateReq{Channel: link.channel, Status: 0, Control: link.control}

	err := link.sock.Send(req)
	if err != nil {
		return knxnet.ErrConnectionID, err
	}

	select {
	// Timeout reached or connection has ended.
	case <-ctx.Done():
		return knxnet.ErrConnectionID, contextError(ctx)

	// Received a connection state response.
	case res := <-link.state:
		return res, nil
	}
}

// requestDisc sends a disconnect request to the gateway.
func (conn *Tunnel) requestDisc(link *tunnelLink) {
	// If the peer of a TCP connection has vanished, sending can block. Closing the socket ends this.
	timer := time.AfterFunc(conn.config.ResendInterval, func() { _ = link.sock.Close() })
	defer timer.Stop()

	err := link.sock.Send(&knxnet.DiscReq{
		Channel: link.channel,
		Status:  0,
		Control: link.control,
	})
	if err != nil {
		util.Log(conn, "Error while sending disconnect request: %v", err)
	}
}

// requestTunnel sends a tunnel request to the gateway and waits for an appropriate acknowledgement.
func (conn *Tunnel) requestTunnel(data cemi.Message) error {
	// Sequence numbers cannot be reused, therefore we must protect against that.
	conn.seqMu.Lock()
	defer conn.seqMu.Unlock()

	link, err := conn.waitLink()
	if err != nil {
		return err
	}

	// The lock also keeps the sequence numbers of KNX Data Secure in the right order.
	data, err = conn.dataSecure.protect(data)
	if err != nil {
		return err
	}

	return conn.sendRequest(link, func(seqNumber uint8) knxnet.ServicePackable {
		return &knxnet.TunnelReq{Channel: link.channel, SeqNumber: seqNumber, Payload: data}
	})
}

// sendRequest sends a request that contains a sequence number and waits for its acknowledgement. The
// caller must hold seqMu.
func (conn *Tunnel) sendRequest(
	link *tunnelLink,
	build func(seqNumber uint8) knxnet.ServicePackable,
) error {
	if conn.config.UseTCP {
		// In TCP mode there are no acknowledegments at the KNXnet/IP level and the sequence number is
		// not used. We don't require dealing with resending and other failure scenarios.
		err := link.sock.Send(build(0))
		if err != nil {
			// Part of the request may have been sent, so the stream is unusable.
			conn.failLink(link)
			return link.sendError(err)
		}

		return nil
	}

	var err error

	req := build(link.seqNumber)

	// Discard late responses to earlier requests.
	drain(link.ack)

	for attempt := range maxRequestAttempts {
		err = link.sendData(req)
		if err != nil {
			// If this is not the first attempt, the gateway may have received the request.
			if attempt > 0 {
				conn.failLink(link)
			}

			return link.sendError(err)
		}

		err = link.waitAck(conn.config.ResendInterval)
		if err == nil || err == ErrConnectionLost {
			return err
		}
	}

	// We don't know if the gateway has received the request. If it did, it would discard the next
	// request with the same sequence number, so we need a new connection.
	conn.failLink(link)

	return err
}

// checkConnState returns false if the gateway does not confirm the connection repeatedly, or if the
// context is done.
func (conn *Tunnel) checkConnState(ctx context.Context, link *tunnelLink) bool {
	for attempt := range maxHeartbeatAttempts {
		// If the gateway has responded with an error, asking again at once would be pointless.
		if attempt > 0 && !sleep(ctx, conn.config.ResendInterval) {
			return false
		}

		state, err := conn.requestConnState(ctx, link)
		if err == nil && state == knxnet.NoError {
			return true
		}

		if ctx.Err() != nil {
			return false
		}

		if err != nil {
			util.Log(conn, "Error while requesting connection state: %v", err)
		} else {
			util.Log(conn, "Bad connection state: %v", state)
		}
	}

	return false
}

// serveHeartbeat periodically checks if the gateway is still alive. It ends when the context is done
// or the check has failed. The latter is reported through the failed channel.
func (conn *Tunnel) serveHeartbeat(ctx context.Context, link *tunnelLink, failed chan<- struct{}) {
	for sleep(ctx, conn.config.HeartbeatInterval) {
		if !conn.checkConnState(ctx, link) {
			close(failed)
			return
		}
	}
}

// handleDiscReq validates the request.
func (conn *Tunnel) handleDiscReq(link *tunnelLink, req *knxnet.DiscReq) error {
	// Validate the request channel.
	if req.Channel != link.channel {
		return errors.New("invalid communication channel in disconnect request")
	}

	// We don't need to check if this errors or not. It doesn't matter.
	_ = link.sock.Send(&knxnet.DiscRes{Channel: req.Channel, Status: 0})

	return nil
}

// handleDiscRes validates the response.
func (conn *Tunnel) handleDiscRes(link *tunnelLink, res *knxnet.DiscRes) error {
	// Validate the response channel.
	if res.Channel != link.channel {
		return errors.New("invalid communication channel in disconnect response")
	}

	return nil
}

// pushInbound queues the message without blocking packet processing indefinitely.
func (conn *Tunnel) pushInbound(msg cemi.Message) {
	select {
	case conn.inbound <- msg:
	default:
		util.Log(conn, "Inbound queue is full; dropping tunnel indication")
	}
}

// handleTunnelReq validates the request, pushes the data to the client and acknowledges the
// request for the gateway.
func (conn *Tunnel) handleTunnelReq(
	link *tunnelLink,
	req *knxnet.TunnelReq,
	seqNumber *uint8,
) error {
	return conn.acceptRequest(link, req.Channel, req.SeqNumber, seqNumber, func() {
		// Send tunnel data to the client without blocking this goroutine for too long.
		if msg := conn.dataSecure.unprotect(req.Payload); msg != nil {
			conn.pushInbound(msg)
		}
	})
}

// acceptRequest validates a request with the given channel and sequence number, and acknowledges it for
// the gateway. It calls deliver unless the request is a repetition.
// 03_08_04 Tunnelling v01.07.01 AS.pdf
// 2.6 Frame confirmation
func (conn *Tunnel) acceptRequest(
	link *tunnelLink,
	channel, received uint8,
	seqNumber *uint8,
	deliver func(),
) error {
	// Validate the request channel.
	if channel != link.channel {
		return errors.New("invalid communication channel in tunnel request")
	}

	// In TCP connections, we don't need to check the sequence number and we don't need to acknowledge the
	// tunnelling request.
	if conn.config.UseTCP {
		deliver()
		return nil
	}

	expected := *seqNumber

	// Is the sequence number what we expected?
	if received == expected {
		*seqNumber++

		deliver()
	} else if received != expected-1 {
		// The sequence number is out of the range which we would have to acknowledge.
		return errors.New("out of sequence tunnel acknowledgement")
	}

	// Send the acknowledgement.
	return link.sendData(&knxnet.TunnelRes{
		Channel:   link.channel,
		SeqNumber: received,
		Status:    0,
	})
}

// handleTunnelRes validates the response and relays it to a sender that is awaiting an
// acknowledgement.
func (conn *Tunnel) handleTunnelRes(link *tunnelLink, res *knxnet.TunnelRes) error {
	// Validate the request channel.
	if res.Channel != link.channel {
		return errors.New("invalid communication channel in tunnel response")
	}

	// If nobody reads the responses, there is no pending request.
	select {
	case link.ack <- res:
	default:
	}

	return nil
}

// handleConnStateRes validates the response and passes it to the heartbeat worker.
func (conn *Tunnel) handleConnStateRes(link *tunnelLink, res *knxnet.ConnStateRes) error {
	// Validate the request channel.
	if res.Channel != link.channel {
		return errors.New("invalid communication channel in connection state response")
	}

	// If there is already a response, the worker has not asked for another one.
	select {
	case link.state <- res.Status:
	default:
	}

	return nil
}

var (
	errHeartbeatFailed = errors.New("heartbeat did not succeed")
	errInboundClosed   = errors.New("socket's inbound channel is closed")
	errDisconnected    = errors.New("gateway terminated the connection")
	errRequestFailed   = errors.New("request has not been confirmed")
	errTunnelClosed    = errors.New("tunnel is closed")
)

// process incoming packets until the connection fails or the context is done.
func (conn *Tunnel) process(ctx context.Context, link *tunnelLink) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	heartbeatFailed := make(chan struct{})

	go conn.serveHeartbeat(ctx, link, heartbeatFailed)

	var seqNumber uint8

	for {
		select {
		// Termination has been requested.
		case <-ctx.Done():
			return errTunnelClosed

		// Heartbeat worker signals a failure.
		case <-heartbeatFailed:
			return errHeartbeatFailed

		// A sender signals a failure.
		case <-link.failed:
			return errRequestFailed

		// A message has been received or the channel is closed.
		case msg, open := <-link.sock.Inbound():
			if !open {
				return errInboundClosed
			}

			// Determine what to do with the message.
			switch msg := msg.(type) {
			case *knxnet.DiscReq:
				err := conn.handleDiscReq(link, msg)
				if err == nil {
					return errDisconnected
				}

				util.Log(conn, "Error while handling disconnect request %v: %v", msg, err)

			case *knxnet.DiscRes:
				err := conn.handleDiscRes(link, msg)
				if err == nil {
					return errDisconnected
				}

				util.Log(conn, "Error while handling disconnect response %v: %v", msg, err)

			case *knxnet.TunnelReq:
				err := conn.handleTunnelReq(link, msg, &seqNumber)
				if err != nil {
					util.Log(conn, "Error while handling tunnel request %v: %v", msg, err)
				}

			case *knxnet.TunnelRes:
				err := conn.handleTunnelRes(link, msg)
				if err != nil {
					util.Log(conn, "Error while handling tunnel response %v: %v", msg, err)
				}

			case *knxnet.TunnelFeatureRes:
				err := conn.handleFeatureRes(link, msg, &seqNumber)
				if err != nil {
					util.Log(conn, "Error while handling feature response %v: %v", msg, err)
				}

			case *knxnet.TunnelFeatureInfo:
				err := conn.handleFeatureInfo(link, msg, &seqNumber)
				if err != nil {
					util.Log(conn, "Error while handling feature information %v: %v", msg, err)
				}

			case *knxnet.DescriptionRes:
				// If there is already a description, nobody has asked for another one.
				select {
				case link.description <- msg:
				default:
				}

			case *knxnet.ConnStateRes:
				err := conn.handleConnStateRes(link, msg)
				if err != nil {
					util.Log(
						conn,
						"Error while handling connection state response: %v", err,
					)
				}
			}
		}
	}
}

// serve serves the tunnel connection. If the connection is lost, it tries to establish a new one.
func (conn *Tunnel) serve(ctx context.Context, link *tunnelLink) {
	util.Log(conn, "Started worker")
	defer util.Log(conn, "Worker exited")

	// Release the context if reconnecting fails.
	defer conn.cancel()
	defer close(conn.ended)
	defer close(conn.inbound)
	defer close(conn.featureInfo)

	for {
		started := time.Now()

		err := conn.process(ctx, link)

		// From now on, new requests wait for the next connection and pending ones are aborted.
		conn.dropLink(link)
		close(link.down)

		// Tell the gateway to release the channel, unless it already did.
		if err != errDisconnected && err != errInboundClosed {
			conn.requestDisc(link)
		}

		_ = link.sock.Close()

		if ctx.Err() != nil {
			return
		}

		util.Log(conn, "Connection lost, attempting reconnect: %v", err)

		// Do not flood a gateway which accepts connections but ends them at once.
		if !sleep(ctx, conn.config.ResendInterval-time.Since(started)) {
			return
		}

		link, err = conn.reconnect(ctx)
		if err != nil {
			util.Log(conn, "Reconnect failed: %v", err)
			return
		}

		util.Log(conn, "Reconnect succeeded")
		conn.setLink(link)

		go conn.restoreFeatureInfo(link)
	}
}
