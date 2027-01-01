// Copyright 2026 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.
// Described in 03_08_07 KNXnetIP Remote Configuration and Diagnosis v01.02.02.pdf

package knxnet

import (
	"errors"
	"fmt"
	"net"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/util"
)

const (
	friendlyNameMaxLen = 30
)

// DescriptionType describes the type of a DeviceInformationBlock.
type DescriptionType uint8

const (
	// DescriptionTypeDeviceInfo describes Device information e.g. KNX medium.
	DescriptionTypeDeviceInfo DescriptionType = 0x01

	// DescriptionTypeSupportedServiceFamilies describes Service families supported by the device.
	DescriptionTypeSupportedServiceFamilies DescriptionType = 0x02

	// DescriptionTypeIPConfig describes IP configuration.
	DescriptionTypeIPConfig DescriptionType = 0x03

	// DescriptionTypeIPCurrentConfig describes current IP configuration.
	DescriptionTypeIPCurrentConfig DescriptionType = 0x04

	// DescriptionTypeKNXAddresses describes KNX addresses.
	DescriptionTypeKNXAddresses DescriptionType = 0x05

	// DescriptionTypeTunnellingInfo describes the tunnels of a server. It is only part of extended
	// search responses.
	DescriptionTypeTunnellingInfo DescriptionType = 0x07

	// DescriptionTypeExtendedDeviceInfo describes further device information, such as the state of the
	// medium. It is only part of extended search responses.
	DescriptionTypeExtendedDeviceInfo DescriptionType = 0x08

	// DescriptionTypeManufacturerData describes a DIB structure for further data defined by device manufacturer.
	DescriptionTypeManufacturerData DescriptionType = 0xfe
)

// KNXMedium describes the KNX medium type.
type KNXMedium uint8

const (
	// KNXMediumTP1 is the TP1 medium
	KNXMediumTP1 KNXMedium = 0x02
	// KNXMediumPL110 is the PL110 medium
	KNXMediumPL110 KNXMedium = 0x04
	// KNXMediumRF is the RF medium
	KNXMediumRF KNXMedium = 0x10
	// KNXMediumIP is the IP medium
	KNXMediumIP KNXMedium = 0x20
)

// ProjectInstallationIdentifier describes a KNX project installation identifier.
type ProjectInstallationIdentifier uint16

// DeviceStatus describes the device status.
type DeviceStatus uint8

// DeviceSerialNumber desribes the serial number of a device.
type DeviceSerialNumber [6]byte

// DeviceInformationBlock contains information about a device.
type DeviceInformationBlock struct {
	Type                    DescriptionType
	Medium                  KNXMedium
	Status                  DeviceStatus
	Source                  cemi.IndividualAddr
	ProjectIdentifier       ProjectInstallationIdentifier
	SerialNumber            DeviceSerialNumber
	RoutingMulticastAddress Address
	HardwareAddr            net.HardwareAddr
	FriendlyName            string
}

// Size returns the packed size.
func (DeviceInformationBlock) Size() uint {
	return 54
}

// Pack assembles the device information structure in the given buffer.
func (dib *DeviceInformationBlock) Pack(buffer []byte) {
	buf := make([]byte, friendlyNameMaxLen)
	_, _ = util.PackString(buf, friendlyNameMaxLen, dib.FriendlyName)

	// Always 6 bytes, even if the address is not set.
	var hardwareAddr [6]byte

	copy(hardwareAddr[:], dib.HardwareAddr)

	util.PackSome(
		buffer,
		uint8(dib.Size()), uint8(DescriptionTypeDeviceInfo),
		uint8(dib.Medium), uint8(dib.Status),
		uint16(dib.Source),
		uint16(dib.ProjectIdentifier),
		dib.SerialNumber[:],
		dib.RoutingMulticastAddress[:],
		hardwareAddr[:],
		buf,
	)
}

// Unpack parses the given data in order to initialize the structure.
func (dib *DeviceInformationBlock) Unpack(data []byte) (n uint, err error) {
	var length uint8

	dib.HardwareAddr = make([]byte, 6)
	if n, err = util.UnpackSome(
		data,
		&length, (*uint8)(&dib.Type),
		(*uint8)(&dib.Medium), (*uint8)(&dib.Status),
		(*uint16)(&dib.Source),
		(*uint16)(&dib.ProjectIdentifier),
		dib.SerialNumber[:],
		dib.RoutingMulticastAddress[:],
		[]byte(dib.HardwareAddr),
	); err != nil {
		return
	}

	nn, err := util.UnpackString(data[n:], friendlyNameMaxLen, &dib.FriendlyName)
	if err != nil {
		return n, err
	}

	n += nn

	if length != uint8(dib.Size()) {
		return n, errors.New("device info structure length is invalid")
	}

	return
}

// SupportedServicesDIB contains information about the supported services of a device.
type SupportedServicesDIB struct {
	Type     DescriptionType
	Families []ServiceFamily
}

// Size returns the packed size.
func (sdib SupportedServicesDIB) Size() uint {
	size := uint(2)
	for _, f := range sdib.Families {
		size += f.Size()
	}

	return size
}

// Pack assembles the supported services structure in the given buffer.
func (sdib *SupportedServicesDIB) Pack(buffer []byte) {
	util.PackSome(
		buffer,
		uint8(sdib.Size()), uint8(DescriptionTypeSupportedServiceFamilies),
	)

	offset := uint(2)
	for _, f := range sdib.Families {
		f.Pack(buffer[offset:])
		offset += f.Size()
	}
}

// Unpack parses the given data in order to initialize the structure.
func (sdib *SupportedServicesDIB) Unpack(data []byte) (n uint, err error) {
	var length uint8
	if n, err = util.UnpackSome(
		data,
		&length, (*uint8)(&sdib.Type),
	); err != nil {
		return
	}

	for n < uint(length) {
		f := ServiceFamily{}

		nn, err := f.Unpack(data[n:])
		if err != nil {
			return n, errors.New("unable to unpack service family")
		}

		n += nn

		sdib.Families = append(sdib.Families, f)
	}

	if length != uint8(sdib.Size()) {
		return n, errors.New("invalid length for Supported Services structure")
	}

	return
}

// IpAssignment is the IP assignment method, p. 12.
type IpAssignment uint8

// IpCapabilities is i.e. DHCP, p. 12.
type IpCapabilities uint8

// IpConfigDIB contains information about the IP configuration.
type IpConfigDIB struct {
	Type           DescriptionType
	IpAddress      Address
	SubnetMask     Address
	DefaultGateway Address
	IPCapabilities IpCapabilities
	IPAssignment   IpAssignment
}

// Size returns the packed size.
func (IpConfigDIB) Size() uint {
	return 16
}

// Pack assembles the device information structure in the given buffer.
func (ipconf *IpConfigDIB) Pack(buffer []byte) {
	util.PackSome(
		buffer,
		uint8(ipconf.Size()), uint8(DescriptionTypeIPConfig),
		ipconf.IpAddress[:], ipconf.SubnetMask[:], ipconf.DefaultGateway[:],
		uint8(ipconf.IPCapabilities),
		uint8(ipconf.IPAssignment),
	)
}

// Unpack parses the given data in order to initialize the structure.
func (ipconf *IpConfigDIB) Unpack(data []byte) (n uint, err error) {
	var length uint8

	if n, err = util.UnpackSome(
		data,
		&length, (*uint8)(&ipconf.Type),
		ipconf.IpAddress[:], ipconf.SubnetMask[:], ipconf.DefaultGateway[:],
		(*uint8)(&ipconf.IPCapabilities), (*uint8)(&ipconf.IPAssignment),
	); err != nil {
		return
	}

	if length != uint8(ipconf.Size()) {
		return n, errors.New("ipconfigdib structure length is invalid")
	}

	return
}

// CurConfigDIB contains information about the current IP configuration.
type CurConfigDIB struct {
	Type           DescriptionType
	IpAddress      Address
	SubnetMask     Address
	DefaultGateway Address
	DHCPServer     Address
	IPAssignment   IpAssignment
	Reserved       byte
}

// Size returns the packed size.
func (CurConfigDIB) Size() uint {
	return 20
}

// Pack assembles the device information structure in the given buffer.
func (curconf *CurConfigDIB) Pack(buffer []byte) {
	util.PackSome(
		buffer,
		uint8(curconf.Size()), uint8(DescriptionTypeIPCurrentConfig),
		curconf.IpAddress[:], curconf.SubnetMask[:],
		curconf.DefaultGateway[:], curconf.DHCPServer[:],
		uint8(curconf.IPAssignment), curconf.Reserved,
	)
}

// Unpack parses the given data in order to initialize the structure.
func (curconf *CurConfigDIB) Unpack(data []byte) (n uint, err error) {
	var length uint8

	if n, err = util.UnpackSome(
		data,
		&length, (*uint8)(&curconf.Type),
		curconf.IpAddress[:], curconf.SubnetMask[:],
		curconf.DefaultGateway[:], curconf.DHCPServer[:],
		(*uint8)(&curconf.IPAssignment), &curconf.Reserved,
	); err != nil {
		return
	}

	if length != uint8(curconf.Size()) {
		return n, errors.New("curconfigdib structure length is invalid")
	}

	return
}

// KnxAddrDIB contains information about the current IP configuration.
type KnxAddrDIB struct {
	Type         DescriptionType
	KNXAddresses []cemi.IndividualAddr
}

// Size returns the packed size. This is the size, type + all
// the individual addresses.
func (knxaddr *KnxAddrDIB) Size() uint {
	return uint(2 + len(knxaddr.KNXAddresses)*2)
}

// Pack assembles the device information structure in the given buffer.
func (knxaddr *KnxAddrDIB) Pack(buffer []byte) {
	util.PackSome(
		buffer, uint8(knxaddr.Size()), uint8(DescriptionTypeKNXAddresses),
	)

	offset := uint(2)
	for _, e := range knxaddr.KNXAddresses {
		util.PackSome(buffer[offset:], uint16(e))
		offset += 2
	}
}

// Unpack parses the given data in order to initialize the structure.
func (knxaddr *KnxAddrDIB) Unpack(data []byte) (n uint, err error) {
	var length uint8

	if n, err = util.UnpackSome(data, &length, (*uint8)(&knxaddr.Type)); err != nil {
		return
	}

	for n < uint(length) {
		var k cemi.IndividualAddr

		nn, err := util.UnpackSome(data[n:], (*uint16)(&k))
		if err != nil {
			return n, errors.New("unable to unpack individual address")
		}

		n += nn

		knxaddr.KNXAddresses = append(knxaddr.KNXAddresses, k)
	}

	if length != uint8(knxaddr.Size()) {
		return n, errors.New("knxaddr structure length is invalid")
	}

	return
}

// ExtendedDeviceInfoDIB contains further information about a device.
// 03_08_02 Core v01.06.02 AS.pdf
// 7.5.4.9 Extended Device Information DIB
type ExtendedDeviceInfoDIB struct {
	Type DescriptionType

	// State of the connection to the KNX medium, as in the property PID_MEDIUM_STATUS. It is 0 if
	// communication is possible.
	MediumStatus uint8

	// Maximum APDU length of the device itself.
	MaxAPDULength uint16

	// Device descriptor type 0, the mask version.
	DeviceDescriptor uint16
}

// Size returns the packed size.
func (ExtendedDeviceInfoDIB) Size() uint {
	return 8
}

// Pack assembles the structure in the given buffer.
func (info *ExtendedDeviceInfoDIB) Pack(buffer []byte) {
	util.PackSome(
		buffer,
		uint8(info.Size()), uint8(DescriptionTypeExtendedDeviceInfo),
		info.MediumStatus, uint8(0), info.MaxAPDULength, info.DeviceDescriptor,
	)
}

// Unpack parses the given data in order to initialize the structure. Additional data is ignored,
// because the figure in the specification leaves room for it.
func (info *ExtendedDeviceInfoDIB) Unpack(data []byte) (n uint, err error) {
	var length, reserved uint8

	if n, err = util.UnpackSome(
		data,
		&length, (*uint8)(&info.Type),
		&info.MediumStatus, &reserved, &info.MaxAPDULength, &info.DeviceDescriptor,
	); err != nil {
		return
	}

	if uint(length) < info.Size() {
		return n, errors.New("extended device info structure length is invalid")
	}

	return
}

// These are the bits of a tunnelling slot status.
const (
	tunnellingSlotFree       = 1 << 0
	tunnellingSlotAuthorised = 1 << 1
	tunnellingSlotUsable     = 1 << 2
)

// TunnellingSlot describes one of the tunnels that a server supports.
//
// Do not rely on the status alone: an MDT SCN-IP100.03 reports 0 for all slots, although they can be
// used.
type TunnellingSlot struct {
	IndividualAddr cemi.IndividualAddr
	Status         uint16
}

// Free tells if no client uses the slot.
func (slot TunnellingSlot) Free() bool {
	return slot.Status&tunnellingSlotFree != 0
}

// Authorised tells if the slot can be used without further authorisation. Outside of a secure session,
// it is false if the slot requires a secure session.
func (slot TunnellingSlot) Authorised() bool {
	return slot.Status&tunnellingSlotAuthorised != 0
}

// Usable tells if the slot can currently be used. It is false if, for example, another slot with the same
// address is occupied.
func (slot TunnellingSlot) Usable() bool {
	return slot.Status&tunnellingSlotUsable != 0
}

// TunnellingInfoDIB contains information about the tunnels of a server.
// 03_08_02 Core v01.06.02 AS.pdf
// 7.5.4.8 Tunnelling Information DIB
type TunnellingInfoDIB struct {
	Type DescriptionType

	// Maximum APDU length that the tunnels support.
	MaxAPDULength uint16

	Slots []TunnellingSlot
}

// Size returns the packed size.
func (info *TunnellingInfoDIB) Size() uint {
	return uint(4 + len(info.Slots)*4)
}

// Pack assembles the structure in the given buffer.
func (info *TunnellingInfoDIB) Pack(buffer []byte) {
	util.PackSome(
		buffer, uint8(info.Size()), uint8(DescriptionTypeTunnellingInfo), info.MaxAPDULength,
	)

	offset := uint(4)
	for _, slot := range info.Slots {
		util.PackSome(buffer[offset:], uint16(slot.IndividualAddr), slot.Status)
		offset += 4
	}
}

// Unpack parses the given data in order to initialize the structure.
func (info *TunnellingInfoDIB) Unpack(data []byte) (n uint, err error) {
	var length uint8

	if n, err = util.UnpackSome(
		data, &length, (*uint8)(&info.Type), &info.MaxAPDULength,
	); err != nil {
		return
	}

	for n < uint(length) {
		var slot TunnellingSlot

		nn, err := util.UnpackSome(data[n:], (*uint16)(&slot.IndividualAddr), &slot.Status)
		if err != nil {
			return n, errors.New("unable to unpack tunnelling slot")
		}

		n += nn

		info.Slots = append(info.Slots, slot)
	}

	if uint(length) != info.Size() {
		return n, errors.New("tunnelling info structure length is invalid")
	}

	return
}

// ServiceFamilyType describes a KNXnet service family type.
type ServiceFamilyType uint8

const (
	// ServiceFamilyTypeIPCore is the KNXnet/IP Core family type.
	ServiceFamilyTypeIPCore ServiceFamilyType = 0x02
	// ServiceFamilyTypeIPDeviceManagement is the KNXnet/IP Device Management family type.
	ServiceFamilyTypeIPDeviceManagement ServiceFamilyType = 0x03
	// ServiceFamilyTypeIPTunnelling is the KNXnet/IP Tunnelling family type.
	ServiceFamilyTypeIPTunnelling ServiceFamilyType = 0x04
	// ServiceFamilyTypeIPRouting is the KNXnet/IP Routing family type.
	ServiceFamilyTypeIPRouting ServiceFamilyType = 0x05
	// ServiceFamilyTypeIPRemoteLogging is the KNXnet/IP Remote Logging family type.
	ServiceFamilyTypeIPRemoteLogging ServiceFamilyType = 0x06
	// ServiceFamilyTypeIPRemoteConfigurationAndDiagnosis is the KNXnet/IP Remote
	// Configuration and Diagnosis family type.
	ServiceFamilyTypeIPRemoteConfigurationAndDiagnosis ServiceFamilyType = 0x07
	// ServiceFamilyTypeIPObjectServer is the KNXnet/IP Object Server family type.
	ServiceFamilyTypeIPObjectServer ServiceFamilyType = 0x08
	// ServiceFamilyTypeSecurity is the KNX IP Secure family type. Servers only report it in extended
	// search responses.
	ServiceFamilyTypeSecurity ServiceFamilyType = 0x09
)

// ServiceFamily describes a KNXnet service supported by a device.
type ServiceFamily struct {
	Type    ServiceFamilyType
	Version uint8
}

// Size returns the packed size.
func (ServiceFamily) Size() uint {
	return 2
}

// Pack assembles the service family structure in the given buffer.
func (f *ServiceFamily) Pack(buffer []byte) {
	util.PackSome(
		buffer,
		uint8(f.Type), f.Version,
	)
}

// Unpack parses the given data in order to initialize the structure.
func (f *ServiceFamily) Unpack(data []byte) (n uint, err error) {
	return util.UnpackSome(data, (*uint8)(&f.Type), &f.Version)
}

// DescriptionBlock is returned by a Search Request, a Description Request
// or a DiagnosticRequest. Not all DIBs may be returned. A DIB is present if its Type is set.
type DescriptionBlock struct {
	DeviceHardware    DeviceInformationBlock
	SupportedServices SupportedServicesDIB
	IpConfig          IpConfigDIB
	CurConfig         CurConfigDIB
	KnxAddr           KnxAddrDIB
	ExtendedInfo      ExtendedDeviceInfoDIB
	Tunnelling        TunnellingInfoDIB
	UnknownBlocks     []UnknownDescriptionBlock
}

// Unpack parses the given service payload in order to initialize the Description Block.
// It can cope with not in sequence and unknown Device Information Blocks (DIB). Malformed DIBs are
// skipped, except for the device information and the supported services, which are mandatory.
func (di *DescriptionBlock) Unpack(data []byte) (n uint, err error) {
	return di.unpack(data, false)
}

// unpackOptional parses an optional DIB. The target is only changed if this succeeds. Otherwise, the
// DIB is skipped, or an error is returned if strict is set.
func unpackOptional[T any, P interface {
	*T
	util.Unpackable
}](di *DescriptionBlock, data []byte, target P, strict bool) error {
	var dib T

	if _, err := P(&dib).Unpack(data); err != nil {
		if strict {
			return err
		}

		util.Log(di, "Skipped malformed DIB with code 0x%02x: %v", data[1], err)

		return nil
	}

	*target = dib

	return nil
}

func (di *DescriptionBlock) unpack(data []byte, strict bool) (n uint, err error) {
	var (
		length uint8
		ty     DescriptionType
	)

	n = 0
	for n < uint(len(data)) {
		remaining := uint(len(data)) - n
		if remaining < 2 {
			return n, fmt.Errorf("truncated DIB header")
		}

		// DIBs should always have a length and a type.
		_, err := util.UnpackSome(data[n:], &length, (*uint8)(&ty))
		if err != nil {
			return n, err
		}
		if length < 2 || uint(length) > remaining {
			return n, fmt.Errorf("invalid DIB length %d", length)
		}

		switch ty {
		case DescriptionTypeDeviceInfo:
			_, err = di.DeviceHardware.Unpack(data[n : n+uint(length)])
			if err != nil {
				return 0, err
			}

			n += uint(length)

		case DescriptionTypeSupportedServiceFamilies:
			_, err = di.SupportedServices.Unpack(data[n : n+uint(length)])
			if err != nil {
				return 0, err
			}

			n += uint(length)

		case DescriptionTypeIPConfig:
			err = unpackOptional(di, data[n:n+uint(length)], &di.IpConfig, strict)
			if err != nil {
				return 0, err
			}

			n += uint(length)

		case DescriptionTypeIPCurrentConfig:
			err = unpackOptional(di, data[n:n+uint(length)], &di.CurConfig, strict)
			if err != nil {
				return 0, err
			}

			n += uint(length)

		case DescriptionTypeKNXAddresses:
			err = unpackOptional(di, data[n:n+uint(length)], &di.KnxAddr, strict)
			if err != nil {
				return 0, err
			}

			n += uint(length)

		case DescriptionTypeExtendedDeviceInfo:
			err = unpackOptional(di, data[n:n+uint(length)], &di.ExtendedInfo, strict)
			if err != nil {
				return 0, err
			}

			n += uint(length)

		case DescriptionTypeTunnellingInfo:
			err = unpackOptional(di, data[n:n+uint(length)], &di.Tunnelling, strict)
			if err != nil {
				return 0, err
			}

			n += uint(length)

		case DescriptionTypeManufacturerData:
			u := UnknownDescriptionBlock{Type: ty}

			// known DIBs without data will be silently ignored.
			if length > 2 {
				_, err = u.Unpack(data[n+2 : n+uint(length)])
				if err != nil {
					return 0, err
				}

				di.UnknownBlocks = append(di.UnknownBlocks, u)
				util.Log(di, "DIB not parsed: 0x%02x", ty)
			}

			n += uint(length)

		default:
			util.Log(di, "Found unsupported DIB with code: 0x%02x", ty)

			n += uint(length)
		}
	}

	return n, err
}

// packables returns the DIBs that are present. The first two are mandatory in search and
// description responses, hence they can be requested in any case.
func (di *DescriptionBlock) packables(mandatory bool) []util.Packable {
	var dibs []util.Packable

	if mandatory || di.DeviceHardware.Type != 0 {
		dibs = append(dibs, &di.DeviceHardware)
	}

	if mandatory || di.SupportedServices.Type != 0 {
		dibs = append(dibs, &di.SupportedServices)
	}

	if di.IpConfig.Type != 0 {
		dibs = append(dibs, &di.IpConfig)
	}

	if di.CurConfig.Type != 0 {
		dibs = append(dibs, &di.CurConfig)
	}

	if di.KnxAddr.Type != 0 {
		dibs = append(dibs, &di.KnxAddr)
	}

	if di.ExtendedInfo.Type != 0 {
		dibs = append(dibs, &di.ExtendedInfo)
	}

	if di.Tunnelling.Type != 0 {
		dibs = append(dibs, &di.Tunnelling)
	}

	for i := range di.UnknownBlocks {
		dibs = append(dibs, &di.UnknownBlocks[i])
	}

	return dibs
}

// sizeOf returns the total packed size.
func sizeOf(items []util.Packable) uint {
	var size uint
	for _, item := range items {
		size += item.Size()
	}

	return size
}

// packAll packs the items one after the other.
func packAll(buffer []byte, items []util.Packable) {
	var offset uint
	for _, item := range items {
		item.Pack(buffer[offset:])
		offset += item.Size()
	}
}

// UnknownDescriptionBlock is a placeholder for unknown DIBs.
type UnknownDescriptionBlock struct {
	Type DescriptionType
	Data []byte
}

// The length field has one byte and includes itself and the type.
const unknownBlockMaxData = 253

// Size returns the packed size.
func (u *UnknownDescriptionBlock) Size() uint {
	return 2 + min(uint(len(u.Data)), unknownBlockMaxData)
}

// Pack assembles the block in the given buffer. Data that does not fit is cut off.
func (u *UnknownDescriptionBlock) Pack(buffer []byte) {
	size := u.Size()
	util.PackSome(buffer, uint8(size), uint8(u.Type), u.Data[:size-2])
}

// Unpack Unknown Description Blocks into a buffer.
func (u *UnknownDescriptionBlock) Unpack(data []byte) (n uint, err error) {
	u.Data = make([]byte, len(data))
	return util.UnpackSome(data, u.Data)
}
