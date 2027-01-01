// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"container/list"
	"errors"
	"math/rand"
	"net"
	"sync"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/knxnet"
	"github.com/mobilarte/knx-exp/knx/util"
)

// A RouterConfig determines certain properties of a Router.
type RouterConfig struct {
	// Specify how many sent messages to retain. Only relevant if ResendLost is enabled.
	RetainCount uint
	// Specifies if the last messages should be sent again when a router indicates that it has lost
	// some messages. The indication does not tell whose messages have been lost, so messages that
	// did arrive can be repeated. This is a problem for relative commands, such as dimming steps.
	// The KNX specification does not mention resending.
	ResendLost bool
	// Specifies the interface used to send and receive KNXNet/IP packets. If the interface
	// is nil, the system-assigned multicast interface is used.
	Interface *net.Interface
	// Specifies if Multicast Loopback should be enabled.
	MulticastLoopbackEnabled bool
	// Pause duration after sending. 0 means the default of 20 ms, a negative value disables the pause.
	// According to the specification, we may choose to always pause for 20 ms after transmitting,
	// but we should always pause for at least 5 ms on a multicast address.
	PostSendPauseDuration time.Duration

	// Secure encrypts all packets with KNX IP Secure, if it is not nil. All devices of the multicast group
	// must use the same key. Plain packets are discarded. NewRouter then takes up to about 3 times the
	// latency, as it has to determine the time of the group, see knxnet.ListenRouterSecure.
	Secure *knxnet.SecureRouterConfig

	// DataSecure encrypts the telegrams to secure group addresses with KNX Data Secure, if it is not nil. It
	// is independent of Secure.
	DataSecure *DataSecureConfig

	// IndividualAddr is the source address of telegrams that are sent with DataSecure. No other device may use
	// it, and the receivers must know it as a sender. If it is zero, these telegrams can only be received.
	IndividualAddr cemi.IndividualAddr
}

// DefaultRouterConfig is a good default configuration for a Router client.
var DefaultRouterConfig = RouterConfig{
	RetainCount:              32,
	MulticastLoopbackEnabled: false,
	PostSendPauseDuration:    20 * time.Millisecond,
}

// checkRouterConfig replaces values that are not set by their defaults.
func checkRouterConfig(config RouterConfig) RouterConfig {
	if config.RetainCount == 0 {
		config.RetainCount = DefaultRouterConfig.RetainCount
	}

	if config.PostSendPauseDuration == 0 {
		config.PostSendPauseDuration = DefaultRouterConfig.PostSendPauseDuration
	}

	return config
}

// A Router provides the means to communicate with KNXnet/IP routers in a IP multicast group.
// It supports sending and receiving CEMI-encoded frames, aswell as basic flow control.
type Router struct {
	sock          knxnet.Socket
	config        RouterConfig
	inbound       chan cemi.Message
	sendMu        sync.Mutex
	postSendPause time.Duration
	flow          flowControl
	dataSecure    *dataSecure
	done          chan struct{}

	retainMu sync.Mutex
	retainer *list.List
}

// NewRouter creates a new Router that joins the given multicast group. You may pass a
// zero-initialized value as parameter config, the default values will be set up.
func NewRouter(multicastAddress string, config RouterConfig) (*Router, error) {
	config = checkRouterConfig(config)

	secure, err := newDataSecure(config.DataSecure, config.IndividualAddr, time.Now())
	if err != nil {
		return nil, err
	}

	sock, err := listenRouter(multicastAddress, config)
	if err != nil {
		return nil, err
	}

	r := &Router{
		sock:          sock,
		config:        config,
		inbound:       make(chan cemi.Message, inboundBufferSize),
		retainer:      list.New(),
		postSendPause: config.PostSendPauseDuration,
		dataSecure:    secure,
		done:          make(chan struct{}),
	}

	go r.serve()

	return r, nil
}

func listenRouter(multicastAddress string, config RouterConfig) (knxnet.Socket, error) {
	// A nil pointer must not become a socket that is not nil.
	if config.Secure != nil {
		sock, err := knxnet.ListenRouterSecure(
			config.Interface, multicastAddress, config.MulticastLoopbackEnabled, *config.Secure)
		if err != nil {
			return nil, err
		}

		return sock, nil
	}

	sock, err := knxnet.ListenRouterOnInterface(config.Interface, multicastAddress, config.MulticastLoopbackEnabled)
	if err != nil {
		return nil, err
	}

	return sock, nil
}

// Send transmits a packet. It blocks while a router indicates that it is busy.
func (router *Router) Send(data cemi.Message) error {
	if err := checkMessage(data); err != nil {
		return err
	}

	return router.send(data, true)
}

// Inbound returns the channel which transmits incoming data. The channel will be closed when the
// underlying Socket closes its inbound channel (which happens on read errors or upon closing it). With
// RouterConfig.DataSecure, indications for secure group addresses are already decrypted and verified.
func (router *Router) Inbound() <-chan cemi.Message {
	return router.inbound
}

// SecureTime returns the time of the multicast group in milliseconds. It can be stored and used as
// knxnet.SecureRouterConfig.InitialTime after a restart. Without RouterConfig.Secure, it is 0.
func (router *Router) SecureTime() uint64 {
	if sock, ok := router.sock.(*knxnet.SecureRouterSocket); ok {
		return sock.Time()
	}

	return 0
}

// Close closes the underlying socket and terminates the Router thereby.
func (router *Router) Close() {
	err := router.sock.Close()
	if err != nil {
		util.Log(router, "Error closing socket: %v", err)
	}
}

// pushInbound queues the message without blocking packet processing indefinitely.
func (router *Router) pushInbound(msg cemi.Message) {
	select {
	case router.inbound <- msg:
	default:
		util.Log(router, "Inbound queue is full; dropping routing indication")
	}
}

// send transmits a packet. Messages that are resent must not be retained, because the retainer
// already contains them.
func (router *Router) send(data cemi.Message, retain bool) (err error) {
	// Messages are sent one after the other. The server goroutine must not acquire this lock, so that
	// it can receive messages in the meantime.
	router.sendMu.Lock()

	defer func() {
		// This is called as a goroutine in order to not block the return of Send.
		go func() {
			if err == nil && router.postSendPause > 0 {
				time.Sleep(router.postSendPause)
			}

			router.sendMu.Unlock()
		}()
	}()

	if !router.flow.wait(router.done) {
		return errors.New("router is closed")
	}

	// Messages that are resent need a new sequence number, so they are retained without encryption.
	protected, err := router.dataSecure.protect(data)
	if err != nil {
		return err
	}

	err = router.sock.Send(&knxnet.RoutingInd{Payload: protected})
	if err == nil && retain && router.config.ResendLost {
		router.retainMu.Lock()
		defer router.retainMu.Unlock()

		// Store this for potential resending.
		// TODO: Ensure that the retained value is independent from the parameter, i.e. not modified
		//       when the user changes a member of data.
		router.retainer.PushBack(data)

		// We don't want to keep more messages than necessary. The overhead needs to be removed.
		for uint(router.retainer.Len()) > router.config.RetainCount {
			router.retainer.Remove(router.retainer.Front())
		}
	}

	return err
}

// getLastMessages returns the last count messages from the retainer in FIFO order.
func (router *Router) getLastMessages(count uint16) []cemi.Message {
	router.retainMu.Lock()
	defer router.retainMu.Unlock()

	messages := make([]cemi.Message, min(int(count), router.retainer.Len()))

	elem := router.retainer.Back()
	for i := len(messages) - 1; i >= 0; i-- {
		messages[i] = elem.Value.(cemi.Message)
		elem = elem.Prev()
	}

	return messages
}

// resendLost resends the last count messages. They stay in the retainer.
func (router *Router) resendLost(count uint16) {
	go router.sendMultiple(router.getLastMessages(count))
}

// serve listens for incoming routing-related packets.
func (router *Router) serve() {
	util.Log(router, "Started worker")
	defer util.Log(router, "Worker exited")

	defer close(router.inbound)
	defer close(router.done)

	for msg := range router.sock.Inbound() {
		switch msg := msg.(type) {
		case *knxnet.RoutingInd:
			// Try to push it to the client without blocking this goroutine too long.
			if payload := router.dataSecure.unprotect(msg.Payload); payload != nil {
				router.pushInbound(payload)
			}

		case *knxnet.RoutingBusy:
			// The control field makes no difference, because no value other than 0 is supported.
			router.flow.busy(time.Now(), msg.WaitTime, rand.Float64())

		case *knxnet.RoutingLost:
			util.Log(router, "A router has lost %d messages, status: %v", msg.Count, msg.Status)

			if router.config.ResendLost {
				router.resendLost(msg.Count)
			}
		}
	}
}

// sendMultiple resends each message from the slice. Doesn't matter if one fails, all will be tried.
func (router *Router) sendMultiple(messages []cemi.Message) {
	for _, message := range messages {
		err := router.send(message, false)
		if err != nil {
			util.Log(router, "Error sendMultiple: %v", err)
		}
	}
}

// GroupRouter is a Router that provides only a group communication interface.
type GroupRouter struct {
	*Router
	inbound chan GroupEvent
}

// NewGroupRouter creates a new Router for group communication.
func NewGroupRouter(multicastAddress string, config RouterConfig) (gr GroupRouter, err error) {
	gr.Router, err = NewRouter(multicastAddress, config)
	if err == nil {
		gr.inbound = make(chan GroupEvent, inboundBufferSize)
		go serveGroupInbound(gr.Router.Inbound(), gr.inbound)
	}

	return
}

// Send a group communication.
func (gr *GroupRouter) Send(event GroupEvent) error {
	if err := checkGroupEvent(event); err != nil {
		return err
	}

	return gr.Router.Send(&cemi.LDataInd{LData: buildGroupOutbound(event)})
}

// Inbound returns the channel on which group communication can be received.
func (gr *GroupRouter) Inbound() <-chan GroupEvent {
	return gr.inbound
}
