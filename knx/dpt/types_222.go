// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"errors"
	"fmt"
	"math"
)

// packSetpoints encodes each setpoint with its own type. NaN is sent as 7FFFh.
func packSetpoints[T interface{ Pack() []byte }](setpoints ...T) []byte {
	data := []byte{0}

	for _, setpoint := range setpoints {
		data = append(data, setpoint.Pack()[1:]...)
	}

	return data
}

// unpackSetpoints decodes each setpoint with its own type. 7FFFh means that only this setpoint is not valid,
// see 03_07_02, 4.23, page 169. It becomes NaN, because an error would also discard the others.
func unpackSetpoints[T ~float64, P interface {
	*T
	DatapointValue
}](data []byte, setpoints ...P) error {
	if len(data) != 1+2*len(setpoints) {
		return ErrInvalidLength
	}

	for i, setpoint := range setpoints {
		err := setpoint.Unpack([]byte{0, data[1+2*i], data[2+2*i]})
		if errors.Is(err, ErrInvalidData) {
			*setpoint = T(math.NaN())
		} else if err != nil {
			return err
		}
	}

	return nil
}

// isValidSetpoints checks the range of each setpoint. It is necessary because Pack sends values outside of it
// as the closest limit. NaN is allowed, unlike in 9.xxx, as it can be sent and received.
func isValidSetpoints[T interface {
	~float64
	Validator
}](setpoints ...T) bool {
	for _, setpoint := range setpoints {
		if !math.IsNaN(float64(setpoint)) && !setpoint.IsValid() {
			return false
		}
	}

	return true
}

// DPT_222100 represents DPT 222.100 (HVAC) / DPT_TempRoomSetpSetF16[3].
// Reference: 03_07_02, 4.23.1, page 169.
// The setpoints are encoded like DPT 9.001. NaN means that a setpoint is not valid. It is
// transmitted as 7FFFh, and the other setpoints can still be used.
type DPT_222100 struct {
	Comfort DPT_9001
	Standby DPT_9001
	Economy DPT_9001
}

func (d DPT_222100) Pack() []byte {
	return packSetpoints(d.Comfort, d.Standby, d.Economy)
}

func (d *DPT_222100) Unpack(data []byte) error {
	var value DPT_222100

	if err := unpackSetpoints(data, &value.Comfort, &value.Standby, &value.Economy); err != nil {
		return err
	}

	*d = value

	return nil
}

func (d DPT_222100) Unit() string {
	return "°C"
}

// IsValid checks the range of each setpoint, see isValidSetpoints.
func (d DPT_222100) IsValid() bool {
	return isValidSetpoints(d.Comfort, d.Standby, d.Economy)
}

func (d DPT_222100) String() string {
	return fmt.Sprintf("%s | %s | %s", d.Comfort, d.Standby, d.Economy)
}

// DPT_222101 represents DPT 222.101 (HVAC) / DPT_TempRoomSetpSetShiftF16[3].
// Reference: 03_07_02, 4.23.2, page 170.
// The shifts of the setpoints are encoded like DPT 9.002. NaN means that a shift is not valid. It is
// transmitted as 7FFFh, and the other shifts can still be used.
type DPT_222101 struct {
	Comfort DPT_9002
	Standby DPT_9002
	Economy DPT_9002
}

func (d DPT_222101) Pack() []byte {
	return packSetpoints(d.Comfort, d.Standby, d.Economy)
}

func (d *DPT_222101) Unpack(data []byte) error {
	var value DPT_222101

	if err := unpackSetpoints(data, &value.Comfort, &value.Standby, &value.Economy); err != nil {
		return err
	}

	*d = value

	return nil
}

func (d DPT_222101) Unit() string {
	return "K"
}

// IsValid checks the range of each setpoint, see isValidSetpoints.
func (d DPT_222101) IsValid() bool {
	return isValidSetpoints(d.Comfort, d.Standby, d.Economy)
}

func (d DPT_222101) String() string {
	return fmt.Sprintf("%s | %s | %s", d.Comfort, d.Standby, d.Economy)
}
