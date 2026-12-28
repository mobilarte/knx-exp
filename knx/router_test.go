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

	router := &Router{sock: client, config: RouterConfig{RetainCount: 3}, retainer: list.New()}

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
