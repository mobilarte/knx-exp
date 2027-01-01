// Licensed under the MIT license which can be found in the LICENSE file.

// Described in 03_08_02 Core v01.06.02 AS.pdf, 7.6.3 SEARCH_REQUEST_EXTENDED and
// 7.6.4 SEARCH_RESPONSE_EXTENDED.

package knxnet

import (
	"errors"
	"fmt"
	"net"

	"github.com/mobilarte/knx-exp/knx/util"
)

// SearchParameterType is the type of a search request parameter (SRP).
type SearchParameterType uint8

const (
	// SearchParameterProgrammingMode selects servers that are in programming mode.
	SearchParameterProgrammingMode SearchParameterType = 0x01

	// SearchParameterMACAddress selects the server with a MAC address.
	SearchParameterMACAddress SearchParameterType = 0x02

	// SearchParameterService selects servers that support a service family.
	SearchParameterService SearchParameterType = 0x03

	// SearchParameterRequestDIBs lists the DIBs that the response should contain.
	SearchParameterRequestDIBs SearchParameterType = 0x04
)

const (
	// The highest bit of the type indicates that a parameter is mandatory.
	searchParameterMandatory = 0x80

	// The length field has one byte and includes itself and the type.
	searchParameterMaxData = 253
)

// A SearchParameter filters the servers that respond to an extended search request, or specifies the
// contents of the response. Servers have to match all filters.
type SearchParameter struct {
	Type SearchParameterType

	// Servers that do not know a mandatory parameter do not respond. Otherwise, they ignore it.
	Mandatory bool

	Data []byte
}

// SelectProgrammingMode selects servers that are in programming mode.
func SelectProgrammingMode() SearchParameter {
	return SearchParameter{Type: SearchParameterProgrammingMode, Mandatory: true}
}

// SelectMACAddress selects the server with the given MAC address.
func SelectMACAddress(addr net.HardwareAddr) SearchParameter {
	return SearchParameter{Type: SearchParameterMACAddress, Mandatory: true, Data: addr}
}

// SelectService selects servers that support the service family in at least the given version.
func SelectService(family ServiceFamilyType, minVersion uint8) SearchParameter {
	return SearchParameter{
		Type: SearchParameterService, Mandatory: true, Data: []byte{uint8(family), minVersion},
	}
}

// RequestDIBs asks for specific DIBs. Servers may leave out DIBs that they do not support, and send
// others in addition. Without this parameter, they send at least the device information, the extended
// device information and the supported services.
func RequestDIBs(types ...DescriptionType) SearchParameter {
	data := make([]byte, 0, len(types)+1)
	for _, ty := range types {
		data = append(data, uint8(ty))
	}

	// The length of the structure must be even.
	if len(data)%2 != 0 {
		data = append(data, 0)
	}

	return SearchParameter{Type: SearchParameterRequestDIBs, Data: data}
}

// Size returns the packed size.
func (param *SearchParameter) Size() uint {
	return 2 + min(uint(len(param.Data)), searchParameterMaxData)
}

// Pack assembles the structure in the given buffer. Data that does not fit is cut off.
func (param *SearchParameter) Pack(buffer []byte) {
	size := param.Size()
	ty := uint8(param.Type)

	if param.Mandatory {
		ty |= searchParameterMandatory
	}

	util.PackSome(buffer, uint8(size), ty, param.Data[:size-2])
}

// Unpack parses the given data in order to initialize the structure.
func (param *SearchParameter) Unpack(data []byte) (n uint, err error) {
	var length, ty uint8

	if n, err = util.UnpackSome(data, &length, &ty); err != nil {
		return
	}

	if length < 2 || int(length) > len(data) {
		return n, fmt.Errorf("invalid search parameter length %d", length)
	}

	param.Type = SearchParameterType(ty &^ searchParameterMandatory)
	param.Mandatory = ty&searchParameterMandatory != 0
	param.Data = nil

	if length > 2 {
		param.Data = make([]byte, length-2)
		copy(param.Data, data[n:length])
	}

	return uint(length), nil
}

// check makes sure that servers can understand the parameter.
func (param *SearchParameter) check() error {
	length := len(param.Data)

	switch param.Type {
	case SearchParameterProgrammingMode:
		if length != 0 {
			return errors.New("search parameter for the programming mode must not contain data")
		}

	case SearchParameterMACAddress:
		if length != 6 {
			return fmt.Errorf("MAC address in search parameter has %d bytes instead of 6", length)
		}

	case SearchParameterService:
		if length != 2 {
			return fmt.Errorf("service in search parameter has %d bytes instead of 2", length)
		}

	case SearchParameterRequestDIBs:
		if length == 0 || length%2 != 0 || length > searchParameterMaxData {
			return fmt.Errorf("invalid number of DIBs in search parameter: %d", length)
		}

	default:
		return fmt.Errorf("unknown search parameter type %#x", uint8(param.Type))
	}

	return nil
}

// A SearchReqExt is an extended search request. It can be sent via multicast, or to the control endpoint
// of a single server. Only servers with version 2 of the core services have to respond.
type SearchReqExt struct {
	HostInfo
	Parameters []SearchParameter
}

// NewSearchReqExt creates a new extended search request, addr defines where KNXnet/IP servers should
// send the response to.
func NewSearchReqExt(addr net.Addr, params ...SearchParameter) (*SearchReqExt, error) {
	for i := range params {
		if err := params[i].check(); err != nil {
			return nil, err
		}
	}

	hostinfo, err := HostInfoFromAddress(addr)
	if err != nil {
		return nil, err
	}

	return &SearchReqExt{HostInfo: hostinfo, Parameters: params}, nil
}

// Service returns the service identifier for extended search requests.
func (SearchReqExt) Service() ServiceID {
	return SearchReqExtService
}

// Size returns the packed size.
func (req *SearchReqExt) Size() uint {
	return sizeOf(req.packables())
}

// Pack assembles the service payload in the given buffer.
func (req *SearchReqExt) Pack(buffer []byte) {
	packAll(buffer, req.packables())
}

// Unpack parses the given service payload in order to initialize the structure.
func (req *SearchReqExt) Unpack(data []byte) (n uint, err error) {
	if n, err = req.HostInfo.Unpack(data); err != nil {
		return
	}

	req.Parameters = nil

	for n < uint(len(data)) {
		var param SearchParameter

		m, err := param.Unpack(data[n:])
		n += m

		if err != nil {
			return n, err
		}

		req.Parameters = append(req.Parameters, param)
	}

	return n, nil
}

// packables returns the parts of the message.
func (req *SearchReqExt) packables() []util.Packable {
	items := []util.Packable{&req.HostInfo}
	for i := range req.Parameters {
		items = append(items, &req.Parameters[i])
	}

	return items
}

// A SearchResExt is a response to an extended search request.
type SearchResExt struct {
	Control      HostInfo
	DescriptionB DescriptionBlock
}

// Service returns the service identifier for extended search responses.
func (SearchResExt) Service() ServiceID {
	return SearchResExtService
}

// Size returns the packed size.
func (res *SearchResExt) Size() uint {
	return res.Control.Size() + sizeOf(res.DescriptionB.packables(false))
}

// Pack assembles the service payload in the given buffer.
func (res *SearchResExt) Pack(buffer []byte) {
	res.Control.Pack(buffer)
	packAll(buffer[res.Control.Size():], res.DescriptionB.packables(false))
}

// Unpack parses the given service payload in order to initialize the structure.
func (res *SearchResExt) Unpack(data []byte) (n uint, err error) {
	return util.UnpackSome(data, &res.Control, &res.DescriptionB)
}
