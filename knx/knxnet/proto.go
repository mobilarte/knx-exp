// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

// Package knxnet provides the means to parse and generate frames of the KNXnet/IP protocol.
package knxnet

import (
	"errors"

	"fmt"

	"github.com/mobilarte/knx-exp/knx/util"
)

// headerSize is the length of a KNXnet/IP header in bytes.
const headerSize = 6

// ServiceID identifies the service that is contained in a packet.
type ServiceID uint16

// String generates a string representation of the service.
func (srv ServiceID) String() string {
	return fmt.Sprintf("%#04x", uint16(srv))
}

// Currently supported services.
const (
	SearchReqService         ServiceID = 0x0201
	SearchResService         ServiceID = 0x0202
	DescrReqService          ServiceID = 0x0203
	DescrResService          ServiceID = 0x0204
	ConnReqService           ServiceID = 0x0205
	ConnResService           ServiceID = 0x0206
	ConnStateReqService      ServiceID = 0x0207
	ConnStateResService      ServiceID = 0x0208
	DiscReqService           ServiceID = 0x0209
	DiscResService           ServiceID = 0x020a
	SearchReqExtService      ServiceID = 0x020b
	SearchResExtService      ServiceID = 0x020c
	TunnelReqService         ServiceID = 0x0420
	TunnelResService         ServiceID = 0x0421
	TunnelFeatureGetService  ServiceID = 0x0422
	TunnelFeatureResService  ServiceID = 0x0423
	TunnelFeatureSetService  ServiceID = 0x0424
	TunnelFeatureInfoService ServiceID = 0x0425
	RoutingIndService        ServiceID = 0x0530
	RoutingLostService       ServiceID = 0x0531
	RoutingBusyService       ServiceID = 0x0532
	DiagnosticReqService     ServiceID = 0x0740
	DiagnosticResService     ServiceID = 0x0741
	BasicConfReqService      ServiceID = 0x0742
	BasicConfResetService    ServiceID = 0x0743
	SecureWrapperService     ServiceID = 0x0950
	SessionReqService        ServiceID = 0x0951
	SessionResService        ServiceID = 0x0952
	SessionAuthService       ServiceID = 0x0953
	SessionStatusService     ServiceID = 0x0954
	TimerNotifyService       ServiceID = 0x0955
)

// Service describes a KNXnet/IP service.
type Service interface {
	Service() ServiceID
}

// ServicePackable combines Packable and Service.
type ServicePackable interface {
	util.Packable
	Service
}

// UnknownService is the payload of an unknown service.
type UnknownService struct {
	service ServiceID
	Data    []byte
}

// Service returns the service identifier.
func (us *UnknownService) Service() ServiceID {
	return us.service
}

// Size returns the size of the payload.
func (us *UnknownService) Size() uint {
	return uint(len(us.Data))
}

// Pack the payload into the buffer.
func (us *UnknownService) Pack(buffer []byte) {
	copy(buffer, us.Data)
}

// Unpack copies the entire data.
func (us *UnknownService) Unpack(data []byte) (uint, error) {
	us.Data = make([]byte, len(data))
	return uint(copy(us.Data, data)), nil
}

// Size returns the size of a KNXnet/IP packet.
func Size(service ServicePackable) uint {
	return headerSize + service.Size()
}

// Pack generates a KNXnet/IP packet. Utilizes Size() to determine
// the required size of the buffer.
func Pack(buffer []byte, srv ServicePackable) {
	buffer[0] = headerSize
	buffer[1] = 16
	util.Pack(buffer[2:], uint16(srv.Service()))
	util.Pack(buffer[4:], uint16(srv.Size()+headerSize))
	srv.Pack(buffer[headerSize:])
}

// AllocAndPack allocates a buffer and packs the KNXnet/IP packet into it.
func AllocAndPack(srv ServicePackable) []byte {
	buffer := make([]byte, Size(srv))
	Pack(buffer, srv)

	return buffer
}

// These are errors that might occur during unpacking of the header.
var (
	ErrHeaderLength  = errors.New("header length is not 0x6")
	ErrHeaderVersion = errors.New("protocol version is not 0x10")
	ErrPacketLength  = errors.New("packet length does not match header")
)

type serviceUnpackable interface {
	util.Unpackable
	Service
}

// UnpackHeader extracts information from the KNXnet/IP packet header.
func UnpackHeader(data []byte, serviceID *ServiceID, totalLen *uint16) (uint, error) {
	var headerLen, version uint8

	n, err := util.UnpackSome(data, &headerLen, &version, (*uint16)(serviceID), totalLen)
	if err != nil {
		return n, err
	}

	if headerLen != headerSize {
		return n, ErrHeaderLength
	}

	if version != 16 {
		return n, ErrHeaderVersion
	}

	return n, nil
}

// Unpack parses a KNXnet/IP packet and retrieves its service payload.
//
// On success, the variable pointed to by srv will contain a pointer to a service type.
// You can cast it to the matching against service type, like so:
//
//	var srv Service
//
//	_, err := Unpack(r, &srv)
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	switch srv := srv.(type) {
//		case *ConnRes:
//			// ...
//
//		case *TunnelReq:
//			// ...
//
//		// ...
//	}
func Unpack(data []byte, srv *Service) (uint, error) {
	var (
		srvID    ServiceID
		totalLen uint16
	)

	n, err := UnpackHeader(data, &srvID, &totalLen)
	if err != nil {
		return n, err
	}
	if int(totalLen) != len(data) {
		return n, ErrPacketLength
	}

	var body serviceUnpackable
	switch srvID {
	case SearchReqService:
		body = &SearchReq{}

	case SearchResService:
		body = &SearchRes{}

	case DescrReqService:
		body = &DescriptionReq{}

	case DescrResService:
		body = &DescriptionRes{}

	case ConnReqService:
		body = &ConnReq{}

	case ConnResService:
		body = &ConnRes{}

	case ConnStateReqService:
		body = &ConnStateReq{}

	case ConnStateResService:
		body = &ConnStateRes{}

	case DiscReqService:
		body = &DiscReq{}

	case DiscResService:
		body = &DiscRes{}

	case SearchReqExtService:
		body = &SearchReqExt{}

	case SearchResExtService:
		body = &SearchResExt{}

	case TunnelReqService:
		body = &TunnelReq{}

	case TunnelResService:
		body = &TunnelRes{}

	case TunnelFeatureGetService:
		body = &TunnelFeatureGet{}

	case TunnelFeatureResService:
		body = &TunnelFeatureRes{}

	case TunnelFeatureSetService:
		body = &TunnelFeatureSet{}

	case TunnelFeatureInfoService:
		body = &TunnelFeatureInfo{}

	case RoutingIndService:
		body = &RoutingInd{}

	case RoutingLostService:
		body = &RoutingLost{}

	case RoutingBusyService:
		body = &RoutingBusy{}

	case DiagnosticReqService:
		body = &DiagnosticReq{}

	case DiagnosticResService:
		body = &DiagnosticRes{}

	case BasicConfReqService:
		body = &BasicConfigurationReq{}

	case SecureWrapperService:
		body = &SecureWrapper{}

	case SessionReqService:
		body = &SessionReq{}

	case SessionResService:
		body = &SessionRes{}

	case SessionAuthService:
		body = &SessionAuth{}

	case SessionStatusService:
		body = &SessionStatus{}

	case TimerNotifyService:
		body = &TimerNotify{}

	default:
		body = &UnknownService{service: srvID}
	}

	m, err := body.Unpack(data[n:])
	if err == nil {
		*srv = body
	}

	return n + m, err
}
