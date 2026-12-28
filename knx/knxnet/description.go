// Copyright 2025 Martin Müller
// Licensed under the MIT license which can be found in the LICENSE file.
// Described in 03_08_07 KNXnetIP Remote Configuration and Diagnosis v01.01.02 AS.pdf

package knxnet

import (
	"net"
)

// A DescriptionReq requests a description from a particular KNXnet/IP server via unicast.
type DescriptionReq struct {
	HostInfo
}

// NewDescriptionReq creates a new Description Request, addr defines where
// the KNXnet/IP server should send the response to.
func NewDescriptionReq(addr net.Addr) (req *DescriptionReq, err error) {
	req = &DescriptionReq{}

	req.HostInfo, err = HostInfoFromAddress(addr)
	if err != nil {
		return nil, err
	}

	return req, nil
}

// Service returns the service identifier for a Description Request.
func (DescriptionReq) Service() ServiceID {
	return DescrReqService
}

// A DescriptionRes is a Description Response from a KNXnet/IP server.
type DescriptionRes DescriptionBlock

// Service returns the service identifier for a Description Response.
func (DescriptionRes) Service() ServiceID {
	return DescrResService
}

// Size returns the packed size of a Description Response.
func (res DescriptionRes) Size() uint {
	return sizeOf((*DescriptionBlock)(&res).packables(true))
}

// Pack assembles the Description Response structure in the given buffer.
func (res *DescriptionRes) Pack(buffer []byte) {
	packAll(buffer, (*DescriptionBlock)(res).packables(true))
}

// Unpack parses the given service payload in order to initialize the Description Response.
func (res *DescriptionRes) Unpack(data []byte) (n uint, err error) {
	return (*DescriptionBlock)(res).Unpack(data)
}
