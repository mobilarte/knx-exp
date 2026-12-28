// Copyright 2025 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"time"

	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// DescribeTunnel describes a single KNXnet/IP server. Uses unicast UDP, address format is "ip:port".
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

	req, err := knxnet.NewDescriptionReq(socket.LocalAddr())
	if err != nil {
		return nil, err
	}

	if err := socket.Send(req); err != nil {
		return nil, err
	}

	return waitFor[*knxnet.DescriptionRes](socket.Inbound(), searchTimeout)
}
