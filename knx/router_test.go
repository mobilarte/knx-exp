// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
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
