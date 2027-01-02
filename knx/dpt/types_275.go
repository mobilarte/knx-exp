// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// DPT_275100 represents DPT 275.100 / DPT_TempRoomSetpSetF16[4].
// Reference: KNX master data. It is not part of 03_07_02 v02.02.01.
// The setpoints are encoded like DPT 9.001. NaN means that a setpoint is not valid. It is
// transmitted as 7FFFh, and the other setpoints can still be used.
type DPT_275100 struct {
	Comfort            DPT_9001
	Standby            DPT_9001
	Economy            DPT_9001
	BuildingProtection DPT_9001
}

func (d DPT_275100) Pack() []byte {
	return packSetpoints(d.Comfort, d.Standby, d.Economy, d.BuildingProtection)
}

func (d *DPT_275100) Unpack(data []byte) error {
	var value DPT_275100

	err := unpackSetpoints(data, &value.Comfort, &value.Standby, &value.Economy, &value.BuildingProtection)
	if err != nil {
		return err
	}

	*d = value

	return nil
}

func (d DPT_275100) Unit() string {
	return "°C"
}

// IsValid checks the range of each setpoint, see isValidSetpoints.
func (d DPT_275100) IsValid() bool {
	return isValidSetpoints(d.Comfort, d.Standby, d.Economy, d.BuildingProtection)
}

func (d DPT_275100) String() string {
	return fmt.Sprintf("%s | %s | %s | %s", d.Comfort, d.Standby, d.Economy, d.BuildingProtection)
}

// DPT_275101 represents DPT 275.101 / DPT_TempRoomSetpSetShiftF16[4].
// Reference: KNX master data. It is not part of 03_07_02 v02.02.01.
// The shifts of the setpoints are encoded like DPT 9.002. NaN means that a shift is not valid. It is
// transmitted as 7FFFh, and the other shifts can still be used.
// The KNX master data gives °C as the unit, but these are differences. The standard uses K for 222.101, which
// has the same fields except for the last one.
type DPT_275101 struct {
	Comfort            DPT_9002
	Standby            DPT_9002
	Economy            DPT_9002
	BuildingProtection DPT_9002
}

func (d DPT_275101) Pack() []byte {
	return packSetpoints(d.Comfort, d.Standby, d.Economy, d.BuildingProtection)
}

func (d *DPT_275101) Unpack(data []byte) error {
	var value DPT_275101

	err := unpackSetpoints(data, &value.Comfort, &value.Standby, &value.Economy, &value.BuildingProtection)
	if err != nil {
		return err
	}

	*d = value

	return nil
}

func (d DPT_275101) Unit() string {
	return "K"
}

// IsValid checks the range of each setpoint, see isValidSetpoints.
func (d DPT_275101) IsValid() bool {
	return isValidSetpoints(d.Comfort, d.Standby, d.Economy, d.BuildingProtection)
}

func (d DPT_275101) String() string {
	return fmt.Sprintf("%s | %s | %s | %s", d.Comfort, d.Standby, d.Economy, d.BuildingProtection)
}
