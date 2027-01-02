// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"time"

	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// routeBack asks the server to respond to the address that the request came from. This also works behind
// NAT, for example in WSL or a container, where the server cannot reach our local address.
// 03_08_02 Core, 8.6.2.2 Route Back HPAIs
var routeBack = knxnet.HostInfo{Protocol: knxnet.UDP4}

// DescribeTunnel describes a single KNXnet/IP server. Uses unicast UDP, address format is "ip:port".
// This also works behind NAT.
//
// It returns ErrResponseTimeout if the server does not respond in time.
func DescribeTunnel(address string, searchTimeout time.Duration) (description *knxnet.DescriptionRes, retErr error) {
	socket, err := knxnet.DialTunnelUDP(address)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := socket.Close(); retErr == nil {
			retErr = err
		}
	}()

	if err := socket.Send(&knxnet.DescriptionReq{HostInfo: routeBack}); err != nil {
		return nil, err
	}

	return waitFor[*knxnet.DescriptionRes](socket.Inbound(), searchTimeout)
}

// DescribeTunnelExtended describes a single KNXnet/IP server with an extended search request, which is
// sent via unicast UDP. In addition to DescribeTunnel, the response can contain the security service,
// the tunnels and the state of the KNX medium. The address format is "ip:port". This also works behind NAT.
//
// It returns ErrResponseTimeout if the server does not respond in time. This is also the case if it does not
// support version 2 of the core services, or if it does not match the parameters.
func DescribeTunnelExtended(address string, searchTimeout time.Duration,
	params ...knxnet.SearchParameter) (description *knxnet.SearchResExt, retErr error) {
	socket, err := knxnet.DialTunnelUDP(address)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := socket.Close(); retErr == nil {
			retErr = err
		}
	}()

	req, err := knxnet.NewSearchReqExt(socket.LocalAddr(), params...)
	if err != nil {
		return nil, err
	}

	req.HostInfo = routeBack

	if err := socket.Send(req); err != nil {
		return nil, err
	}

	return waitFor[*knxnet.SearchResExt](socket.Inbound(), searchTimeout)
}
