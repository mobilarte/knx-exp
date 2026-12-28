// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"time"

	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// collect gathers all responses of type T until the timeout is reached. If the socket fails before,
// it returns the responses received so far and an error. All other messages are ignored.
func collect[T knxnet.Service](inbound <-chan knxnet.Service, timeout time.Duration) ([]T, error) {
	results := []T{}
	timer := time.After(timeout)

	for {
		select {
		case msg, open := <-inbound:
			if !open {
				return results, errInboundClosed
			}

			if res, ok := msg.(T); ok {
				results = append(results, res)
			}

		case <-timer:
			return results, nil
		}
	}
}

// waitFor returns the first response of type T. It returns ErrResponseTimeout if there is none.
func waitFor[T knxnet.Service](inbound <-chan knxnet.Service, timeout time.Duration) (T, error) {
	var none T

	timer := time.After(timeout)

	for {
		select {
		case msg, open := <-inbound:
			if !open {
				return none, errInboundClosed
			}

			if res, ok := msg.(T); ok {
				return res, nil
			}

		case <-timer:
			return none, ErrResponseTimeout
		}
	}
}
