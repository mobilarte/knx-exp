// Copyright 2025 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

// Described in 03_08_07 KNXnetIP Remote Configuration and Diagnosis v01.01.02 AS.pdf

package knx

import (
	"net"
	"time"

	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// DiagnosticWithMAC runs a diagnostic with MAC address.
func DiagnosticWithMAC(multicastDiscoveryAddress string, macAddr net.HardwareAddr,
	searchTimeout time.Duration) ([]*knxnet.DiagnosticRes, error) {
	return DiagnosticOnInterface(nil, multicastDiscoveryAddress, macAddr, false, searchTimeout)
}

// DiagnosticInProgMode runs a diagnostic on devices in Programming Mode.
func DiagnosticInProgMode(multicastDiscoveryAddress string,
	searchTimeout time.Duration) ([]*knxnet.DiagnosticRes, error) {
	return DiagnosticOnInterface(nil, multicastDiscoveryAddress, nil, true, searchTimeout)
}

// DiagnosticOnInterface sends the diagnostic request on a specified interface. If the
// interface is nil, the system-assigned multicast interface is used.
func DiagnosticOnInterface(ifi *net.Interface, multicastDiscoveryAddress string,
	macAddr net.HardwareAddr, progMode bool, searchTimeout time.Duration) (results []*knxnet.DiagnosticRes, retErr error) {
	socket, err := knxnet.ListenRouterOnInterface(ifi, multicastDiscoveryAddress, false)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := socket.Close(); retErr == nil {
			retErr = err
		}
	}()

	req, err := newDiagnosticReq(socket, macAddr, progMode)
	if err != nil {
		return nil, err
	}

	if err := socket.Send(req); err != nil {
		return nil, err
	}

	results = []*knxnet.DiagnosticRes{}
	timeout := time.After(searchTimeout)

loop:
	for {
		select {
		case msg := <-socket.Inbound():
			diagnosticRes, ok := msg.(*knxnet.DiagnosticRes)
			if !ok {
				continue
			}

			results = append(results, diagnosticRes)

		case <-timeout:
			break loop
		}
	}

	return results, nil
}

// newDiagnosticReq creates the request for the given socket. Devices respond to the address in the
// request. This has to be the multicast address, because the local address is unspecified and the
// device may not be able to reach this host via unicast.
func newDiagnosticReq(socket *knxnet.RouterSocket, macAddr net.HardwareAddr,
	progMode bool) (*knxnet.DiagnosticReq, error) {
	req, err := knxnet.NewDiagnosticReq(socket.Addr())
	if err != nil {
		return nil, err
	}

	req.SetSelector(progMode, macAddr)

	return req, nil
}
