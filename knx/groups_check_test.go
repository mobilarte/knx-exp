// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"testing"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/knxnet"
)

func TestSend_InvalidMessage(t *testing.T) {
	gw := newTestGatewayUDP(t, nil)

	tunnel, err := NewGroupTunnel(gw.address, TunnelConfig{})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(tunnel.Close)

	// The checks happen before the socket is used.
	router := GroupRouter{Router: &Router{}}

	for name, client := range map[string]GroupClient{"tunnel": &tunnel, "router": &router} {
		if err := client.Send(GroupEvent{Command: 3, Data: []byte{0}}); err == nil {
			t.Errorf("%s: invalid command has been accepted", name)
		}

		if err := client.Send(GroupEvent{Command: GroupWrite, Data: make([]byte, 256)}); err == nil {
			t.Errorf("%s: 256 bytes have been accepted", name)
		}
	}

	for name, send := range map[string]func(cemi.Message) error{
		"tunnel": tunnel.Tunnel.Send, "router": router.Router.Send,
	} {
		for _, msg := range []cemi.Message{nil, &cemi.LDataReq{}, &cemi.LDataInd{}, &cemi.LDataCon{}} {
			if err := send(msg); err == nil {
				t.Errorf("%s: %T without data has been accepted", name, msg)
			}
		}
	}

	if reqs := gw.find(knxnet.TunnelReqService); len(reqs) != 0 {
		t.Errorf("Got %d requests, want 0", len(reqs))
	}

	if err := tunnel.Send(GroupEvent{Command: GroupWrite, Data: make([]byte, 255)}); err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
}
