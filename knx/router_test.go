// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"container/list"
	"slices"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// A burst of events must not be dropped while the reader is busy.
func TestGroupRouter_InboundBurst(t *testing.T) {
	// The group and port are not used by KNX, so that real traffic cannot interfere.
	router, err := NewGroupRouter("239.255.77.77:0", DefaultRouterConfig)
	if err != nil {
		t.Skipf("Multicast is not available: %v", err)
	}
	defer router.Close()

	const count = 20

	// Bypass the network, only the delivery to the reader is of interest.
	for i := range count {
		router.Router.inbound <- &cemi.LDataInd{LData: buildGroupOutbound(GroupEvent{
			Command:     GroupWrite,
			Destination: cemi.GroupAddr(i + 1),
			Data:        []byte{1},
		})}
	}

	// Let the worker process the burst before reading starts.
	time.Sleep(100 * time.Millisecond)

	for i := range count {
		select {
		case event := <-router.Inbound():
			if want := cemi.GroupAddr(i + 1); event.Destination != want {
				t.Fatalf("Event %d: got destination %v, want %v", i, event.Destination, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("Received only %d of %d events", i, count)
		}
	}
}

// Messages can be resent any number of times, without being retained again.
func TestRouter_ResendLost(t *testing.T) {
	client, gateway := newDummySockets()
	defer client.closeIn()
	defer gateway.closeIn()

	router := &Router{sock: client, config: RouterConfig{RetainCount: 3, ResendLost: true}, retainer: list.New()}

	// receive returns the destinations of the next messages.
	receive := func(count int) []uint16 {
		t.Helper()

		var destinations []uint16

		for range count {
			select {
			case msg := <-gateway.Inbound():
				ind := msg.(*knxnet.RoutingInd).Payload.(*cemi.LDataInd)
				destinations = append(destinations, ind.Destination)
			case <-time.After(5 * time.Second):
				t.Fatalf("Received only %v, want %d messages", destinations, count)
			}
		}

		return destinations
	}

	send := func(destination cemi.GroupAddr) {
		t.Helper()

		err := router.Send(&cemi.LDataInd{LData: buildGroupOutbound(GroupEvent{
			Command:     GroupWrite,
			Destination: destination,
			Data:        []byte{1},
		})})
		if err != nil {
			t.Fatal(err)
		}
	}

	for i := range cemi.GroupAddr(4) {
		send(i + 1)
	}

	if got, want := receive(4), []uint16{1, 2, 3, 4}; !slices.Equal(got, want) {
		t.Fatalf("Sent %v, want %v", got, want)
	}

	// The first message has already been dropped from the retainer.
	for _, tt := range []struct {
		count uint16
		want  []uint16
	}{
		{2, []uint16{3, 4}},
		{3, []uint16{2, 3, 4}},
		{100, []uint16{2, 3, 4}},
		{1, []uint16{4}},
	} {
		router.resendLost(tt.count)

		if got := receive(len(tt.want)); !slices.Equal(got, tt.want) {
			t.Errorf("Resend %d: got %v, want %v", tt.count, got, tt.want)
		}
	}

	// Nothing is resent, hence the next message is the new one.
	router.resendLost(0)
	send(5)

	if got, want := receive(1), []uint16{5}; !slices.Equal(got, want) {
		t.Errorf("Got %v, want %v", got, want)
	}

	router.resendLost(3)

	if got, want := receive(3), []uint16{3, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("Got %v, want %v", got, want)
	}
}

// startRouter starts a router that is connected to the returned gateway socket.
func startRouter(t *testing.T, config RouterConfig) (*Router, *dummySocket) {
	t.Helper()

	client, gateway := newDummySockets()
	router := &Router{
		sock:          client,
		config:        checkRouterConfig(config),
		inbound:       make(chan cemi.Message, inboundBufferSize),
		retainer:      list.New(),
		postSendPause: config.PostSendPauseDuration,
		done:          make(chan struct{}),
	}

	go router.serve()

	t.Cleanup(gateway.closeIn)
	t.Cleanup(client.closeIn)

	return router, gateway
}

func groupWrite(destination cemi.GroupAddr) *cemi.LDataInd {
	return &cemi.LDataInd{LData: buildGroupOutbound(GroupEvent{
		Command:     GroupWrite,
		Destination: destination,
		Data:        []byte{1},
	})}
}

// sendInd lets the gateway send services, followed by an indication. It returns after the router has
// processed all of them.
func sendInd(t *testing.T, router *Router, gateway *dummySocket, services ...knxnet.Service) {
	t.Helper()

	for _, srv := range append(services, &knxnet.RoutingInd{Payload: groupWrite(1)}) {
		if err := gateway.sendAny(srv); err != nil {
			t.Fatal(err)
		}
	}

	select {
	case <-router.Inbound():
	case <-time.After(5 * time.Second):
		t.Fatal("Router does not receive messages")
	}
}

func TestRouter_Busy(t *testing.T) {
	const wait = 100 * time.Millisecond

	for _, control := range []uint16{0, 1} {
		router, gateway := startRouter(t, RouterConfig{})
		busy := &knxnet.RoutingBusy{WaitTime: wait, Control: control}
		start := time.Now()

		// Simultaneous frames neither add up nor prevent the router from receiving.
		sendInd(t, router, gateway, busy, busy, busy, busy, busy)

		if elapsed := time.Since(start); elapsed >= wait {
			t.Errorf("Receiving has been blocked for %v", elapsed)
		}

		if err := router.Send(groupWrite(2)); err != nil {
			t.Fatal(err)
		}

		// At most 100 ms + 50 ms. The margin is for slow machines, 5 * 100 ms would be too long.
		if elapsed := time.Since(start); elapsed < wait || elapsed > 4*wait {
			t.Errorf("Sending has been blocked for %v", elapsed)
		}
	}
}

// Messages that already wait to be sent must be held back as well.
func TestRouter_BusyStopsPendingMessages(t *testing.T) {
	router, gateway := startRouter(t, RouterConfig{PostSendPauseDuration: 20 * time.Millisecond})

	const count = 5

	sent := make(chan time.Time, count)

	for range count {
		go func() {
			if err := router.Send(groupWrite(2)); err != nil {
				t.Error(err)
			}

			sent <- time.Now()
		}()
	}

	<-sent
	sendInd(t, router, gateway, &knxnet.RoutingBusy{WaitTime: 100 * time.Millisecond})

	busy := time.Now()

	for range count - 1 {
		// A message may have been sent just before the busy frame has been processed.
		if at := <-sent; at.After(busy) && at.Sub(busy) < 80*time.Millisecond {
			t.Errorf("Message sent %v after the busy frame", at.Sub(busy))
		}
	}
}

func TestRouter_CloseWhileBusy(t *testing.T) {
	router, gateway := startRouter(t, RouterConfig{})

	// Block for much longer than a busy frame could.
	sendInd(t, router, gateway)
	router.flow.mu.Lock()
	router.flow.blockedUntil = time.Now().Add(time.Hour)
	router.flow.mu.Unlock()

	result := make(chan error, 1)
	go func() { result <- router.Send(groupWrite(2)) }()

	// This is what happens when the socket is closed.
	router.sock.(*dummySocket).closeIn()

	select {
	case err := <-result:
		if err == nil {
			t.Error("Expected an error")
		}
	case <-time.After(5 * time.Second):
		t.Error("Send is still blocked")
	}
}

// Lost messages are only resent on request.
func TestRouter_ResendLostOption(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		router, gateway := startRouter(t, RouterConfig{ResendLost: enabled})

		if err := router.Send(groupWrite(7)); err != nil {
			t.Fatal(err)
		}

		<-gateway.Inbound()
		sendInd(t, router, gateway, &knxnet.RoutingLost{Count: 1})

		resent := false

		select {
		case <-gateway.Inbound():
			resent = true
		case <-time.After(200 * time.Millisecond):
		}

		if resent != enabled {
			t.Errorf("ResendLost %t: message resent: %t", enabled, resent)
		}
	}

	if DefaultRouterConfig.ResendLost {
		t.Error("Resending must be off by default")
	}
}

func TestCheckRouterConfig(t *testing.T) {
	if got := checkRouterConfig(RouterConfig{}); got != DefaultRouterConfig {
		t.Errorf("Zero config: got %+v, want %+v", got, DefaultRouterConfig)
	}

	// Explicit values are kept. A negative pause disables it.
	for _, pause := range []time.Duration{-1, 5 * time.Millisecond} {
		config := RouterConfig{RetainCount: 5, ResendLost: true, PostSendPauseDuration: pause}
		if got := checkRouterConfig(config); got != config {
			t.Errorf("Got %+v, want %+v", got, config)
		}
	}
}

func TestNewRouter_PostSendPause(t *testing.T) {
	for _, tt := range []struct {
		pause, want time.Duration
	}{
		{0, 20 * time.Millisecond},
		{5 * time.Millisecond, 5 * time.Millisecond},
		{-1, -1},
	} {
		router, err := NewRouter("239.255.77.77:0", RouterConfig{PostSendPauseDuration: tt.pause})
		if err != nil {
			t.Skipf("Multicast is not available: %v", err)
		}

		if router.postSendPause != tt.want {
			t.Errorf("Pause %v: got %v, want %v", tt.pause, router.postSendPause, tt.want)
		}

		router.Close()
	}
}
