// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"errors"
	"fmt"

	"github.com/mobilarte/knx-exp/knx/util"
)

// InterfaceFeature identifies a feature of a tunnel or of its gateway.
// 03_08_04 Tunnelling v01.07.01 AS.pdf
// 3.6 Definition of the Interface Features
type InterfaceFeature uint8

const (
	// FeatureSupportedEMIType contains the EMI types that the gateway supports. Read only.
	FeatureSupportedEMIType InterfaceFeature = 0x01

	// FeatureDeviceDescriptor is the device descriptor type 0 of the gateway. Read only.
	FeatureDeviceDescriptor InterfaceFeature = 0x02

	// FeatureBusConnectionStatus tells if the gateway is connected to the KNX bus (1) or not (0). Read
	// only, changes are reported.
	FeatureBusConnectionStatus InterfaceFeature = 0x03

	// FeatureManufacturerCode is the KNX manufacturer code of the gateway. Read only.
	FeatureManufacturerCode InterfaceFeature = 0x04

	// FeatureActiveEMIType is the EMI type in use.
	FeatureActiveEMIType InterfaceFeature = 0x05

	// FeatureIndividualAddress is the individual address of the tunnel. Changes are reported. It cannot be
	// written if the gateway is secured.
	FeatureIndividualAddress InterfaceFeature = 0x06

	// FeatureMaxAPDULength is the maximum APDU length for messages to the KNX bus. Read only.
	FeatureMaxAPDULength InterfaceFeature = 0x07

	// FeatureInfoServiceEnable tells if the gateway reports changes of features (1) or not (0). It is 0
	// after every new connection.
	FeatureInfoServiceEnable InterfaceFeature = 0x08
)

// String returns the name of the feature.
func (feature InterfaceFeature) String() string {
	switch feature {
	case FeatureSupportedEMIType:
		return "Supported EMI type"
	case FeatureDeviceDescriptor:
		return "Device descriptor type 0"
	case FeatureBusConnectionStatus:
		return "Bus connection status"
	case FeatureManufacturerCode:
		return "KNX manufacturer code"
	case FeatureActiveEMIType:
		return "Active EMI type"
	case FeatureIndividualAddress:
		return "Interface individual address"
	case FeatureMaxAPDULength:
		return "Maximum APDU length"
	case FeatureInfoServiceEnable:
		return "Interface feature info service enable"
	default:
		return fmt.Sprintf("Unknown interface feature %#02x", uint8(feature))
	}
}

// ReturnCode is the result of reading or writing a feature. Every code except ReturnSuccess is an error.
type ReturnCode uint8

const (
	// ReturnSuccess indicates a successful operation.
	ReturnSuccess ReturnCode = 0x00

	// ReturnMemoryError indicates that the memory cannot be accessed.
	ReturnMemoryError ReturnCode = 0xf1

	// ReturnCommandInvalid indicates that the gateway does not support the command.
	ReturnCommandInvalid ReturnCode = 0xf2

	// ReturnCommandImpossible indicates that the command cannot be executed at the moment.
	ReturnCommandImpossible ReturnCode = 0xf3

	// ReturnLengthExceedsMaxAPDU indicates that the data does not fit into a frame.
	ReturnLengthExceedsMaxAPDU ReturnCode = 0xf4

	// ReturnDataOverflow indicates an attempt to write beyond the reserved space.
	ReturnDataOverflow ReturnCode = 0xf5

	// ReturnDataMin indicates that the value is too low.
	ReturnDataMin ReturnCode = 0xf6

	// ReturnDataMax indicates that the value is too high.
	ReturnDataMax ReturnCode = 0xf7

	// ReturnDataVoid indicates that the value is not valid.
	ReturnDataVoid ReturnCode = 0xf8

	// ReturnTemporarilyNotAvailable indicates that the value cannot be written at the moment.
	ReturnTemporarilyNotAvailable ReturnCode = 0xf9

	// ReturnAccessWriteOnly indicates that the value cannot be read.
	ReturnAccessWriteOnly ReturnCode = 0xfa

	// ReturnAccessReadOnly indicates that the value cannot be written.
	ReturnAccessReadOnly ReturnCode = 0xfb

	// ReturnAccessDenied indicates that the access is not allowed or not available.
	ReturnAccessDenied ReturnCode = 0xfc

	// ReturnAddressVoid indicates that the gateway does not know the feature.
	ReturnAddressVoid ReturnCode = 0xfd

	// ReturnDataTypeConflict indicates that the value has the wrong size.
	ReturnDataTypeConflict ReturnCode = 0xfe

	// ReturnError indicates an error without further information.
	ReturnError ReturnCode = 0xff
)

// String returns a string representation of the return code.
func (code ReturnCode) String() string {
	switch code {
	case ReturnSuccess:
		return "Success"
	case ReturnMemoryError:
		return "Memory error"
	case ReturnCommandInvalid:
		return "Command is not supported"
	case ReturnCommandImpossible:
		return "Command is not possible at the moment"
	case ReturnLengthExceedsMaxAPDU:
		return "Length exceeds the maximum APDU length"
	case ReturnDataOverflow:
		return "Data overflow"
	case ReturnDataMin:
		return "Value is too low"
	case ReturnDataMax:
		return "Value is too high"
	case ReturnDataVoid:
		return "Value is not valid"
	case ReturnTemporarilyNotAvailable:
		return "Temporarily not available"
	case ReturnAccessWriteOnly:
		return "Write only"
	case ReturnAccessReadOnly:
		return "Read only"
	case ReturnAccessDenied:
		return "Access denied"
	case ReturnAddressVoid:
		return "Not present"
	case ReturnDataTypeConflict:
		return "Value has the wrong size"
	case ReturnError:
		return "Error"
	default:
		return fmt.Sprintf("Unknown return code %#02x", uint8(code))
	}
}

// Error implements the error interface.
func (code ReturnCode) Error() string {
	return code.String()
}

// featureHeaderSize is the length of the connection header, the feature identifier and the return code.
const featureHeaderSize = 6

// packFeature assembles the structure that all tunnelling feature services have in common.
// 03_08_04 Tunnelling v01.07.01 AS.pdf
// 5.4.8 TUNNELLING_FEATURE_GET to 5.4.11 TUNNELLING_FEATURE_INFO
func packFeature(
	buffer []byte, channel, seqNumber uint8, feature InterfaceFeature, code ReturnCode, value []byte,
) {
	buffer[0] = 4
	buffer[1] = channel
	buffer[2] = seqNumber
	buffer[3] = 0
	buffer[4] = uint8(feature)
	buffer[5] = uint8(code)
	copy(buffer[featureHeaderSize:], value)
}

// unpackFeature parses the structure that all tunnelling feature services have in common. The value
// can be nil if the service has none.
func unpackFeature(
	data []byte, channel, seqNumber *uint8, feature *InterfaceFeature, code *ReturnCode, value *[]byte,
) (uint, error) {
	var length, reserved uint8

	n, err := util.UnpackSome(
		data, &length, channel, seqNumber, &reserved, (*uint8)(feature), (*uint8)(code),
	)
	if err != nil {
		return n, err
	}

	if length != 4 {
		return n, errors.New("length header is not 4")
	}

	if value != nil {
		*value = append([]byte(nil), data[n:]...)
		n += uint(len(*value))
	}

	return n, nil
}

// A TunnelFeatureGet asks a gateway for the value of a feature.
type TunnelFeatureGet struct {
	// Communication channel
	Channel uint8

	// Sequential number, used to track acknowledgements
	SeqNumber uint8

	// Feature to read
	Feature InterfaceFeature
}

// Service returns the service identifier for reading a feature.
func (TunnelFeatureGet) Service() ServiceID {
	return TunnelFeatureGetService
}

// Size returns the packed size.
func (TunnelFeatureGet) Size() uint {
	return featureHeaderSize
}

// Pack assembles the service payload in the given buffer.
func (req *TunnelFeatureGet) Pack(buffer []byte) {
	packFeature(buffer, req.Channel, req.SeqNumber, req.Feature, 0, nil)
}

// Unpack parses the given service payload in order to initialize the structure.
func (req *TunnelFeatureGet) Unpack(data []byte) (uint, error) {
	var reserved ReturnCode

	return unpackFeature(data, &req.Channel, &req.SeqNumber, &req.Feature, &reserved, nil)
}

// A TunnelFeatureRes is the response to a TunnelFeatureGet or a TunnelFeatureSet.
type TunnelFeatureRes struct {
	// Communication channel
	Channel uint8

	// Sequential number, used to track acknowledgements. It is independent of the one of the request.
	SeqNumber uint8

	// Feature that has been read or written
	Feature InterfaceFeature

	// Result of the operation
	Code ReturnCode

	// Current value. It can be empty if there was an error.
	Value []byte
}

// Service returns the service identifier for the response to a feature request.
func (TunnelFeatureRes) Service() ServiceID {
	return TunnelFeatureResService
}

// Size returns the packed size.
func (res *TunnelFeatureRes) Size() uint {
	return featureHeaderSize + uint(len(res.Value))
}

// Pack assembles the service payload in the given buffer.
func (res *TunnelFeatureRes) Pack(buffer []byte) {
	packFeature(buffer, res.Channel, res.SeqNumber, res.Feature, res.Code, res.Value)
}

// Unpack parses the given service payload in order to initialize the structure.
func (res *TunnelFeatureRes) Unpack(data []byte) (uint, error) {
	return unpackFeature(data, &res.Channel, &res.SeqNumber, &res.Feature, &res.Code, &res.Value)
}

// A TunnelFeatureSet asks a gateway to change the value of a feature.
type TunnelFeatureSet struct {
	// Communication channel
	Channel uint8

	// Sequential number, used to track acknowledgements
	SeqNumber uint8

	// Feature to write
	Feature InterfaceFeature

	// New value
	Value []byte
}

// Service returns the service identifier for writing a feature.
func (TunnelFeatureSet) Service() ServiceID {
	return TunnelFeatureSetService
}

// Size returns the packed size.
func (req *TunnelFeatureSet) Size() uint {
	return featureHeaderSize + uint(len(req.Value))
}

// Pack assembles the service payload in the given buffer.
func (req *TunnelFeatureSet) Pack(buffer []byte) {
	packFeature(buffer, req.Channel, req.SeqNumber, req.Feature, 0, req.Value)
}

// Unpack parses the given service payload in order to initialize the structure.
func (req *TunnelFeatureSet) Unpack(data []byte) (uint, error) {
	var reserved ReturnCode

	return unpackFeature(data, &req.Channel, &req.SeqNumber, &req.Feature, &reserved, &req.Value)
}

// A TunnelFeatureInfo reports the change of a feature. Gateways only send it after the client has set
// FeatureInfoServiceEnable.
type TunnelFeatureInfo struct {
	// Communication channel
	Channel uint8

	// Sequential number, used to track acknowledgements
	SeqNumber uint8

	// Feature that has changed
	Feature InterfaceFeature

	// New value
	Value []byte
}

// Service returns the service identifier for reporting a feature.
func (TunnelFeatureInfo) Service() ServiceID {
	return TunnelFeatureInfoService
}

// Size returns the packed size.
func (info *TunnelFeatureInfo) Size() uint {
	return featureHeaderSize + uint(len(info.Value))
}

// Pack assembles the service payload in the given buffer.
func (info *TunnelFeatureInfo) Pack(buffer []byte) {
	packFeature(buffer, info.Channel, info.SeqNumber, info.Feature, 0, info.Value)
}

// Unpack parses the given service payload in order to initialize the structure.
func (info *TunnelFeatureInfo) Unpack(data []byte) (uint, error) {
	var reserved ReturnCode

	return unpackFeature(data, &info.Channel, &info.SeqNumber, &info.Feature, &reserved, &info.Value)
}
