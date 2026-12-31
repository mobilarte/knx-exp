// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/util"
)

// A RoutingInd indicates to one or more routers that the contents shall be routed.
type RoutingInd struct {
	Payload cemi.Message
}

// Service returns the service identifiers for routing indication.
func (RoutingInd) Service() ServiceID {
	return RoutingIndService
}

// Size returns the packed size.
func (ind *RoutingInd) Size() uint {
	return cemi.Size(ind.Payload)
}

// Pack assembles the service payload in the given buffer.
func (ind *RoutingInd) Pack(buffer []byte) {
	cemi.Pack(buffer, ind.Payload)
}

// Unpack parses the given service payload in order to initialize the structure.
func (ind *RoutingInd) Unpack(data []byte) (uint, error) {
	return cemi.Unpack(data, &ind.Payload)
}

// DeviceState indicates the state of a device.
type DeviceState uint8

// These are known device states.
const (
	DeviceStateOk       DeviceState = 0x00
	DeviceStateKNXError DeviceState = 0x01
	DeviceStateIPError  DeviceState = 0x02
	DeviceStateReserved DeviceState = 0xfc
)

// String converts the device status to a string.
func (status DeviceState) String() string {
	switch status {
	case DeviceStateOk:
		return "Ok"

	case DeviceStateReserved:
		return "Reserved"

	case DeviceStateKNXError:
		return "KNX error"

	case DeviceStateIPError:
		return "IP error"

	default:
		return fmt.Sprintf("Unknown device status %#x", uint8(status))
	}
}

// A RoutingLost indicates that a packet got lost.
type RoutingLost struct {
	// Device status
	Status DeviceState

	// Number of packets lost
	Count uint16
}

// Service returns the service identifiers for routing lost indication.
func (RoutingLost) Service() ServiceID {
	return RoutingLostService
}

// Size returns the packed size.
func (RoutingLost) Size() uint {
	return 4
}

// Pack assembles the service payload in the given buffer.
func (rl *RoutingLost) Pack(buffer []byte) {
	util.PackSome(buffer, uint8(rl.Size()), uint8(rl.Status), rl.Count)
}

// Unpack parses the given service payload in order to initialize the structure.
// 03_08_05 Routing v01.05.02 AS.pdf
// 5.3 ROUTING_LOST_MESSAGE
func (rl *RoutingLost) Unpack(data []byte) (n uint, err error) {
	var length uint8

	if n, err = util.UnpackSome(data, &length, (*uint8)(&rl.Status), &rl.Count); err != nil {
		return
	}

	if length != 4 {
		return n, errors.New("length header is not 4")
	}

	return
}

// A RoutingBusy indicates that a router is busy.
type RoutingBusy struct {
	// Device status
	Status DeviceState

	// Time to wait
	WaitTime time.Duration

	// 0 means that all devices must pause sending. This also applies to other values, unless a device
	// is able to interpret them.
	Control uint16
}

// Service returns the service identifiers for routing busy indication.
func (RoutingBusy) Service() ServiceID {
	return RoutingBusyService
}

// Size returns the packed size.
func (RoutingBusy) Size() uint {
	return 6
}

// Pack assembles the service payload in the given buffer. The wait time is sent in milliseconds and
// limited to 65535 ms.
func (rl *RoutingBusy) Pack(buffer []byte) {
	waitTime := min(max(rl.WaitTime.Milliseconds(), 0), math.MaxUint16)

	util.PackSome(buffer, uint8(rl.Size()), uint8(rl.Status), uint16(waitTime), rl.Control)
}

// Unpack parses the given service payload in order to initialize the structure.
// 03_08_05 Routing v01.05.02 AS.pdf
// 5.4 ROUTING_BUSY
func (rl *RoutingBusy) Unpack(data []byte) (n uint, err error) {
	var (
		length   uint8
		waitTime uint16
	)

	if n, err = util.UnpackSome(
		data, &length, (*uint8)(&rl.Status), &waitTime, &rl.Control,
	); err != nil {
		return
	}

	// The structure has 6 bytes, but the example in 6.3 of the specification contains 4, and devices
	// may have adopted it.
	if length != 6 && length != 4 {
		return n, errors.New("length header is neither 6 nor 4")
	}

	rl.WaitTime = time.Duration(waitTime) * time.Millisecond

	return
}
