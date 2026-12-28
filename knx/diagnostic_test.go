// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"bytes"
	"net"
	"testing"

	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// Devices respond to the address in the request, so it must be the multicast address.
func TestNewDiagnosticReq(t *testing.T) {
	// The group and port are not used by KNX, so that real traffic cannot interfere.
	socket, err := knxnet.ListenRouter("239.255.77.77:36710")
	if err != nil {
		t.Skipf("Multicast is not available: %v", err)
	}

	defer func() { _ = socket.Close() }()

	want := knxnet.HostInfo{
		Protocol: knxnet.UDP4,
		Address:  knxnet.Address{239, 255, 77, 77},
		Port:     36710,
	}
	mac := net.HardwareAddr{1, 2, 3, 4, 5, 6}

	req, err := newDiagnosticReq(socket, mac, false)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if !req.Equals(want) {
		t.Errorf("Got address %+v, want %+v", req.HostInfo, want)
	}

	if req.SelectorType != knxnet.MACSelector || !bytes.Equal(req.MACAddress, mac) {
		t.Errorf("Wrong MAC selector: %+v", req.Selector)
	}

	req, err = newDiagnosticReq(socket, nil, true)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if req.SelectorType != knxnet.PrgModeSelector {
		t.Errorf("Wrong programming mode selector: %+v", req.Selector)
	}
}
