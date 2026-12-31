// Copyright 2025 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.
// Described in 03_08_07 KNXnetIP Remote Configuration and Diagnosis v01.01.02 AS.pdf

package knxnet

import (
	"fmt"
	"net"

	"github.com/mobilarte/knx-exp/knx/util"
)

// DiagnosticSelector allows for selecting specific devices, p. 9.
type DiagnosticSelector uint8

const (
	// PrgModeSelector selects the devices that are in Programming Mode.
	PrgModeSelector DiagnosticSelector = 0x01
	// MACSelector selects a device via MAC address.
	MACSelector DiagnosticSelector = 0x02
)

// Selector is the MAC Selector header p. 9.
type Selector struct {
	Length       uint8
	SelectorType DiagnosticSelector
	MACAddress   []uint8
}

func (sel *Selector) Set(progMode bool, macAddr net.HardwareAddr) {
	if progMode {
		sel.Length = 2
		sel.SelectorType = PrgModeSelector
		sel.MACAddress = nil
	} else if macAddr != nil {
		sel.Length = 8
		sel.SelectorType = MACSelector
		sel.MACAddress = macAddr
	} else {
		sel.Length = 2
		sel.SelectorType = 0
		sel.MACAddress = nil
	}
}

// Size returns the packed size.
func (sel Selector) Size() uint {
	if sel.SelectorType == MACSelector {
		return 8
	}

	return 2
}

// Pack assembles the selector in the given buffer.
func (sel *Selector) Pack(buffer []byte) {
	util.PackSome(buffer, uint8(sel.Size()), uint8(sel.SelectorType))

	if sel.SelectorType == MACSelector {
		clear(buffer[2:8])
		copy(buffer[2:8], sel.MACAddress)
	}
}

func (sel *Selector) Unpack(data []byte) (n uint, err error) {
	if n, err = util.UnpackSome(data, &sel.Length, (*uint8)(&sel.SelectorType)); err != nil {
		return n, err
	}
	if sel.Length < uint8(n) || int(sel.Length) > len(data) {
		return n, fmt.Errorf("invalid selector length %d", sel.Length)
	}

	switch sel.SelectorType {
	case 0, PrgModeSelector:
		if sel.Length != 2 {
			return n, fmt.Errorf("invalid selector length %d", sel.Length)
		}
		sel.MACAddress = nil
	case MACSelector:
		if sel.Length != 8 {
			return n, fmt.Errorf("invalid MAC selector length %d", sel.Length)
		}
		sel.MACAddress = make([]byte, 6)
		if _, err = util.Unpack(data[n:sel.Length], sel.MACAddress); err != nil {
			return n, err
		}
	default:
		return n, fmt.Errorf("unsupported selector type %#x", sel.SelectorType)
	}

	return uint(sel.Length), nil
}

// DiagnosticReq describes a diagnostic request from a particular
// KNXnet/IP Server via multicast or broadcast.
type DiagnosticReq struct {
	HostInfo
	Selector
}

// NewDiagnosticReq creates a new Diagnostic Request, addr defines where
// KNXnet/IP server should send the response to.
func NewDiagnosticReq(addr net.Addr) (*DiagnosticReq, error) {
	req := &DiagnosticReq{}

	var err error

	req.HostInfo, err = HostInfoFromAddress(addr)
	if err != nil {
		return nil, err
	}

	return req, nil
}

// Service returns the service identifier for a Diagnostic Request.
func (DiagnosticReq) Service() ServiceID {
	return DiagnosticReqService
}

func (req *DiagnosticReq) Unpack(data []byte) (uint, error) {
	return util.UnpackSome(data, &req.HostInfo, &req.Selector)
}

func (req *DiagnosticReq) SetSelector(progMode bool, macAddr net.HardwareAddr) {
	req.Set(progMode, macAddr)
}

// Size returns the size of HostInfo plus the variable size of the selector.
func (req DiagnosticReq) Size() uint {
	return req.HostInfo.Size() + req.Selector.Size()
}

// Pack copies the DiagnosticReq structure to the buffer.
func (req DiagnosticReq) Pack(buffer []byte) {
	util.PackSome(buffer, &req.HostInfo, &req.Selector)
}

// DiagnosticRes is a Diagnostic Response from a KNXnet/IP server. It repeats the selector of the
// request, followed by the DIBs. Unlike the request, it does not contain a HostInfo.
type DiagnosticRes struct {
	Selector
	DescriptionBlock
}

// Service returns the service identifier for Diagnostic Response.
func (DiagnosticRes) Service() ServiceID {
	return DiagnosticResService
}

// Size returns the packed size of a Diagnostic Response.
func (res DiagnosticRes) Size() uint {
	return res.Selector.Size() + sizeOf(res.packables(false))
}

// Pack assembles the Diagnostic Response structure in the given buffer.
func (res *DiagnosticRes) Pack(buffer []byte) {
	res.Selector.Pack(buffer)
	packAll(buffer[res.Selector.Size():], res.packables(false))
}

// Unpack parses the given service payload in order to initialize the Diagnostic Response.
func (res *DiagnosticRes) Unpack(data []byte) (n uint, err error) {
	return util.UnpackSome(data, &res.Selector, &res.DescriptionBlock)
}

// BasicConfigurationReq shall be transmitted via multicast or optionally
// via broadcast, p. 5, 9. IPConfig is only sent if any of its fields is set.
type BasicConfigurationReq struct {
	HostInfo
	Selector
	IPConfig IpConfigDIB
}

// NewBasicConfigReq creates a new BasicConfigurationReq.
func NewBasicConfigReq(addr net.Addr) (*BasicConfigurationReq, error) {
	req := &BasicConfigurationReq{}

	var err error

	req.HostInfo, err = HostInfoFromAddress(addr)
	if err != nil {
		return nil, err
	}

	return req, nil
}

func (BasicConfigurationReq) Service() ServiceID {
	return BasicConfReqService
}

func (req BasicConfigurationReq) Size() uint {
	size := req.HostInfo.Size() + req.Selector.Size()

	if req.IPConfig != (IpConfigDIB{}) {
		size += req.IPConfig.Size()
	}

	return size
}

func (req *BasicConfigurationReq) SetSelector(progMode bool, macAddr net.HardwareAddr) {
	req.Set(progMode, macAddr)
}

func (req *BasicConfigurationReq) Pack(buffer []byte) {
	util.PackSome(buffer, &req.HostInfo, &req.Selector)

	if req.IPConfig != (IpConfigDIB{}) {
		req.IPConfig.Pack(buffer[req.HostInfo.Size()+req.Selector.Size():])
	}
}

func (req *BasicConfigurationReq) Unpack(data []byte) (n uint, err error) {
	var block DescriptionBlock

	n, err = util.UnpackSome(data, &req.HostInfo, &req.Selector)
	if err != nil {
		return n, err
	}

	// The DIBs are optional. Malformed ones are not skipped, as a part of the configuration would be lost.
	m, err := block.unpack(data[n:], true)
	n += m

	if err != nil {
		return n, err
	}

	req.IPConfig = block.IpConfig

	return n, nil
}
