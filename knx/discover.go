// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"net"
	"time"

	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// Discover all KNXnet/IP servers.
func Discover(multicastDiscoveryAddress string, searchTimeout time.Duration) ([]*knxnet.SearchRes, error) {
	return DiscoverOnInterface(nil, multicastDiscoveryAddress, searchTimeout)
}

// DiscoverOnInterface discovers all KNXnet/IP servers on a specific interface. If the
// interface is nil, the system-assigned multicast interface is used.
func DiscoverOnInterface(ifi *net.Interface, multicastDiscoveryAddress string,
	searchTimeout time.Duration) (results []*knxnet.SearchRes, retErr error) {
	socket, err := knxnet.ListenRouterOnInterface(ifi, multicastDiscoveryAddress, false)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := socket.Close(); retErr == nil {
			retErr = err
		}
	}()

	req, err := knxnet.NewSearchReq(socket.Addr())
	if err != nil {
		return nil, err
	}

	if err := socket.Send(req); err != nil {
		return nil, err
	}

	return collect[*knxnet.SearchRes](socket.Inbound(), searchTimeout)
}
