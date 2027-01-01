// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/knxnet"
	"github.com/mobilarte/knx-exp/knx/util"
)

const (
	// Version of the tunnelling service that introduced the feature services.
	minFeatureVersion = 2

	// Maximum length of a feature value. All known ones are much shorter.
	maxFeatureLength = 255

	// Maximum number of feature responses that can wait for a sender.
	featureBufferSize = 4
)

// ErrFeaturesNotSupported is returned if the gateway does not support version 2 of the tunnelling
// service, which is required to read or write features.
var ErrFeaturesNotSupported = errors.New("gateway does not support tunnelling features")

// GetFeature reads a feature of the tunnel or of the gateway, for example the state of the bus
// connection. The values are in the byte order of the KNX protocol, most significant byte first.
//
// It returns ErrFeaturesNotSupported if the gateway does not support this. If the gateway rejects the
// request, the error contains the knxnet.ReturnCode.
func (conn *Tunnel) GetFeature(id knxnet.InterfaceFeature) ([]byte, error) {
	conn.featureMu.Lock()
	defer conn.featureMu.Unlock()

	link, err := conn.waitLink()
	if err != nil {
		return nil, err
	}

	res, err := conn.requestFeature(link, id, func(seqNumber uint8) knxnet.ServicePackable {
		return &knxnet.TunnelFeatureGet{Channel: link.channel, SeqNumber: seqNumber, Feature: id}
	})
	if err != nil {
		return nil, fmt.Errorf("reading %q: %w", id, err)
	}

	if len(res.Value) == 0 {
		return nil, fmt.Errorf("reading %q: gateway sent no value", id)
	}

	return trimFeature(id, res.Value), nil
}

// SetFeature writes a feature of the tunnel. The errors are the same as those of GetFeature.
//
// Set knxnet.FeatureInfoServiceEnable to 1 to receive changes from FeatureInfo. The tunnel enables this
// again after reconnecting. Other features are not restored.
//
// Before changing the individual address, make sure that no other device uses the new one.
func (conn *Tunnel) SetFeature(id knxnet.InterfaceFeature, value []byte) error {
	if len(value) == 0 || len(value) > maxFeatureLength {
		return fmt.Errorf("writing %q: invalid length %d", id, len(value))
	}

	conn.featureMu.Lock()
	defer conn.featureMu.Unlock()

	link, err := conn.waitLink()
	if err != nil {
		return err
	}

	if err := conn.writeFeature(link, id, value); err != nil {
		return fmt.Errorf("writing %q: %w", id, err)
	}

	if id == knxnet.FeatureInfoServiceEnable {
		conn.restoreInfo = value[0] != 0
	}

	return nil
}

// FeatureInfo returns the channel for changes that the gateway reports, such as the loss of the bus
// connection. They have to be enabled first, see SetFeature. If the channel is not read, new changes are
// dropped and logged. The channel is closed together with the one from Inbound.
//
// Changes are missed while the tunnel is reconnecting. Use GetFeature to read the current value.
func (conn *Tunnel) FeatureInfo() <-chan knxnet.TunnelFeatureInfo {
	return conn.featureInfo
}

// trimFeature removes the padding that some gateways add to get an even length.
func trimFeature(id knxnet.InterfaceFeature, value []byte) []byte {
	switch id {
	case knxnet.FeatureBusConnectionStatus, knxnet.FeatureActiveEMIType, knxnet.FeatureInfoServiceEnable:
		if len(value) == 2 && value[1] == 0 {
			return value[:1]
		}
	}

	return value
}

// writeFeature requests the change of a feature. The caller must hold featureMu.
func (conn *Tunnel) writeFeature(link *tunnelLink, id knxnet.InterfaceFeature, value []byte) error {
	_, err := conn.requestFeature(link, id, func(seqNumber uint8) knxnet.ServicePackable {
		return &knxnet.TunnelFeatureSet{Channel: link.channel, SeqNumber: seqNumber, Feature: id, Value: value}
	})

	return err
}

// requestFeature sends a feature request and waits for the response. The caller must hold featureMu, as
// responses can only be assigned to a request by their feature.
// 03_08_04 Tunnelling v01.07.01 AS.pdf
// 3 Tunnelling Feature services
func (conn *Tunnel) requestFeature(
	link *tunnelLink,
	id knxnet.InterfaceFeature,
	build func(seqNumber uint8) knxnet.ServicePackable,
) (*knxnet.TunnelFeatureRes, error) {
	// A gateway without this service does not even acknowledge the request, which looks like a broken
	// connection.
	if err := conn.checkFeatures(link); err != nil {
		return nil, err
	}

	// Discard late responses to earlier requests.
	drain(link.features)

	if err := conn.sendFeature(link, build); err != nil {
		return nil, err
	}

	timeout := time.After(conn.config.ResponseTimeout)

	for {
		select {
		case res := <-link.features:
			if res.Feature != id {
				continue
			}

			if res.Code != knxnet.ReturnSuccess {
				return nil, res.Code
			}

			return res, nil

		case <-link.down:
			return nil, ErrConnectionLost

		case <-timeout:
			return nil, ErrResponseTimeout
		}
	}
}

// sendFeature sends the request through the given connection, unless there is already another one.
func (conn *Tunnel) sendFeature(link *tunnelLink, build func(seqNumber uint8) knxnet.ServicePackable) error {
	conn.seqMu.Lock()
	defer conn.seqMu.Unlock()

	conn.linkMu.Lock()
	current := conn.link == link
	conn.linkMu.Unlock()

	if !current {
		return ErrConnectionLost
	}

	return conn.sendRequest(link, build)
}

// checkFeatures asks the gateway for its description to find out if it supports features. The caller must
// hold featureMu.
func (conn *Tunnel) checkFeatures(link *tunnelLink) error {
	if link.hasFeatures {
		return nil
	}

	drain(link.description)

	for range maxRequestAttempts {
		err := link.sock.Send(&knxnet.DescriptionReq{HostInfo: link.control})
		if err != nil {
			return link.sendError(err)
		}

		select {
		case res := <-link.description:
			for _, family := range res.SupportedServices.Families {
				if family.Type == knxnet.ServiceFamilyTypeIPTunnelling && family.Version >= minFeatureVersion {
					link.hasFeatures = true
					return nil
				}
			}

			return ErrFeaturesNotSupported

		case <-link.down:
			return ErrConnectionLost

		case <-time.After(conn.config.ResponseTimeout / maxRequestAttempts):
		}
	}

	return ErrResponseTimeout
}

// restoreFeatureInfo enables the reports on a new connection, if they were enabled on an earlier one.
func (conn *Tunnel) restoreFeatureInfo(link *tunnelLink) {
	for {
		err := conn.tryRestoreFeatureInfo(link)
		if err == nil {
			return
		}

		util.Log(conn, "Error while enabling feature information: %v", err)

		// Trying again does not help if the gateway has rejected the request.
		if _, rejected := errors.AsType[knxnet.ReturnCode](err); rejected || err == ErrFeaturesNotSupported {
			return
		}

		select {
		case <-link.down:
			return
		case <-time.After(conn.config.ResendInterval):
		}
	}
}

func (conn *Tunnel) tryRestoreFeatureInfo(link *tunnelLink) error {
	conn.featureMu.Lock()
	defer conn.featureMu.Unlock()

	if !conn.restoreInfo {
		return nil
	}

	return conn.writeFeature(link, knxnet.FeatureInfoServiceEnable, []byte{1})
}

// handleFeatureRes relays the response to the sender and acknowledges it for the gateway.
func (conn *Tunnel) handleFeatureRes(link *tunnelLink, res *knxnet.TunnelFeatureRes, seqNumber *uint8) error {
	return conn.acceptRequest(link, res.Channel, res.SeqNumber, seqNumber, func() {
		if res.Code == knxnet.ReturnSuccess {
			conn.updateAddr(res.Feature, res.Value)
		}

		// If nobody reads the responses, there is no pending request.
		select {
		case link.features <- res:
		default:
		}
	})
}

// handleFeatureInfo pushes the change to the client and acknowledges it for the gateway.
func (conn *Tunnel) handleFeatureInfo(link *tunnelLink, info *knxnet.TunnelFeatureInfo, seqNumber *uint8) error {
	return conn.acceptRequest(link, info.Channel, info.SeqNumber, seqNumber, func() {
		if len(info.Value) == 0 {
			util.Log(conn, "Ignoring information about %q without a value", info.Feature)
			return
		}

		info.Value = trimFeature(info.Feature, info.Value)
		conn.updateAddr(info.Feature, info.Value)

		select {
		case conn.featureInfo <- *info:
		default:
			util.Log(conn, "Feature information queue is full; dropping %q", info.Feature)
		}
	})
}

// updateAddr stores the individual address if the feature contains it. Only the server routine may call
// this, because it also reads the configured address when it reconnects.
func (conn *Tunnel) updateAddr(id knxnet.InterfaceFeature, value []byte) {
	if id != knxnet.FeatureIndividualAddress || len(value) != 2 {
		return
	}

	addr := cemi.IndividualAddr(binary.BigEndian.Uint16(value))

	conn.linkMu.Lock()
	conn.addr = addr
	conn.linkMu.Unlock()

	// The gateway may no longer have the address that has been requested before.
	if conn.config.IndividualAddr != 0 {
		conn.config.IndividualAddr = addr
	}
}
