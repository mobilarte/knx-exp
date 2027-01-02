// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"errors"
	"fmt"
)

// A DatapointValue is a value of a datapoint.
type DatapointValue interface {
	// Pack the datapoint to a byte array. It cannot return an error: values that the datapoint type
	// does not support are replaced by one that it does, or are sent as they are. If the type
	// implements Validator, use IsValid to check the value before.
	Pack() []byte

	// Unpack the datapoint value from a byte array. It returns an error if the value is out of range.
	// Reserved codes of enumerations are accepted, use IsValid to recognize them.
	Unpack(data []byte) error
}

// DatapointMeta gives meta information about a datapoint.
type DatapointMeta interface {
	// Unit returns the unit of this datapoint type or
	// empty string if it doesn't have a unit.
	Unit() string

	// fmt.Stringer provides a string representation of the datapoint.
	fmt.Stringer
}

// Validator is implemented by datapoints that do not support every value of their Go type. The others do
// not need it, as Pack sends all of their values unchanged.
type Validator interface {
	// IsValid checks if the value is supported by the datapoint type, so that Pack does not change it
	// beyond its resolution.
	IsValid() bool
}

// Datapoint represents a datapoint with both its value and metadata.
type Datapoint interface {
	DatapointValue
	DatapointMeta
}

var (
	// ErrInvalidLength is returned when the application data has unexpected length.
	ErrInvalidLength = errors.New("application data has invalid length")
	// ErrInvalidData is returned when a bit or content denotes invalid data per KNX specification.
	ErrInvalidData = errors.New("application data is noted as invalid")
	// ErrOutOfRange is returned when the unpacked value is out of range.
	ErrOutOfRange = errors.New("application data is out of range")
	// ErrBadReservedBits is returned when reserved bits are populated. All types check this, and Pack
	// always sends them as 0.
	// E.g. when bit number 5 of an r4B4 field is populated.
	ErrBadReservedBits = errors.New("reserved bits in the application data have been populated")
)
