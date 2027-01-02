// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// DPT_22100 represents DPT 22.100 (DHW control) / DPT_StatusDHWC.
// Reference: 03_07_02, 4.5.1, page 126.
//
//   - b0: Fault
//   - b1: DHWLoadActive
//   - b2: LegioProtActive
//   - b3: DHWPushActive
//   - b4: OtherEnergySourceActive
//   - b5: SolarEnergyOnly
//   - b6: SolarEnergySupport
//   - b7: TempOptimShiftActive
type DPT_22100 uint16

func (d DPT_22100) Pack() []byte {
	return packU16(d & 0x00FF)
}

func (d *DPT_22100) Unpack(data []byte) error {
	return unpackB16(data, d, 0x00FF)
}

func (d DPT_22100) Unit() string {
	return ""
}

// IsValid is necessary because bits 8 to 15 are reserved. Pack sends them as 0.
func (d DPT_22100) IsValid() bool {
	return d&^0x00FF == 0
}

// String returns the bits from b7 to b0.
func (d DPT_22100) String() string {
	return fmt.Sprintf("%08b", uint16(d))
}

// DPT_22101 represents DPT 22.101 (HVAC) / DPT_StatusRHCC.
// Reference: 03_07_02, 4.5.2, page 127.
//
//   - b0: Fault
//   - b1: StatusEcoH
//   - b2: TempFlowLimit
//   - b3: TempReturnLimit
//   - b4: StatusMorningBoostH
//   - b5: StatusStartOptim
//   - b6: StatusStopOptim
//   - b7: HeatingDisabled
//   - b8: HeatCoolMode, 0 is cooling and 1 is heating
//   - b9: StatusEcoC
//   - b10: StatusPreCool
//   - b11: CoolingDisabled
//   - b12: DewPointStatus
//   - b13: FrostAlarm
//   - b14: OverheatAlarm
type DPT_22101 uint16

func (d DPT_22101) Pack() []byte {
	return packU16(d & 0x7FFF)
}

func (d *DPT_22101) Unpack(data []byte) error {
	return unpackB16(data, d, 0x7FFF)
}

func (d DPT_22101) Unit() string {
	return ""
}

// IsValid is necessary because bit 15 is reserved. Pack sends them as 0.
func (d DPT_22101) IsValid() bool {
	return d&^0x7FFF == 0
}

// String returns the bits from b14 to b0.
func (d DPT_22101) String() string {
	return fmt.Sprintf("%015b", uint16(d))
}

// DPT_22102 represents DPT 22.102 / DPT_CombinedStatus_HVA.
// Reference: KNX master data. It is not part of 03_07_02 v02.02.01.
//
//   - b0: valve is open
//   - b1: short circuit
//   - b2: overload
//   - b3: valve kick
//   - b4: service mode
//   - b5: manual operation (overridden)
//   - b6: forced position
//   - b7: locked position
//   - b8: calibration mode
type DPT_22102 uint16

func (d DPT_22102) Pack() []byte {
	return packU16(d & 0x01FF)
}

func (d *DPT_22102) Unpack(data []byte) error {
	return unpackB16(data, d, 0x01FF)
}

func (d DPT_22102) Unit() string {
	return ""
}

// IsValid is necessary because bits 9 to 15 are reserved. Pack sends them as 0.
func (d DPT_22102) IsValid() bool {
	return d&^0x01FF == 0
}

// String returns the bits from b8 to b0.
func (d DPT_22102) String() string {
	return fmt.Sprintf("%09b", uint16(d))
}

// DPT_22103 represents DPT 22.103 / DPT_CombinedStatus_RTC.
// Reference: KNX master data. It is not part of 03_07_02 v02.02.01.
//
//   - b0: general failure
//   - b1: active mode, 0 is cooling and 1 is heating
//   - b2: dew point status
//   - b3: frost alarm
//   - b4: overheat alarm
//   - b5: controller inactive
//   - b6: additional heating or cooling stage
//   - b7: heating mode enabled
//   - b8: cooling mode enabled
type DPT_22103 uint16

func (d DPT_22103) Pack() []byte {
	return packU16(d & 0x01FF)
}

func (d *DPT_22103) Unpack(data []byte) error {
	return unpackB16(data, d, 0x01FF)
}

func (d DPT_22103) Unit() string {
	return ""
}

// IsValid is necessary because bits 9 to 15 are reserved. Pack sends them as 0.
func (d DPT_22103) IsValid() bool {
	return d&^0x01FF == 0
}

// String returns the bits from b8 to b0.
func (d DPT_22103) String() string {
	return fmt.Sprintf("%09b", uint16(d))
}

// DPT_221000 represents DPT 22.1000 (System) / DPT_Media.
// Reference: 03_07_02, 8.3.1, page 208.
// A bit is set if the medium is supported.
//
//   - b1: TP1
//   - b2: PL110
//   - b4: RF
//   - b5: KNX IP
type DPT_221000 uint16

func (d DPT_221000) Pack() []byte {
	return packU16(d & 0x0036)
}

func (d *DPT_221000) Unpack(data []byte) error {
	return unpackB16(data, d, 0x0036)
}

func (d DPT_221000) Unit() string {
	return ""
}

// IsValid is necessary because bits 0, 3 and 6 to 15 are reserved. Pack sends them as 0.
func (d DPT_221000) IsValid() bool {
	return d&^0x0036 == 0
}

// String returns the bits from b5 to b0.
func (d DPT_221000) String() string {
	return fmt.Sprintf("%06b", uint16(d))
}

// DPT_221010 represents DPT 22.1010 (System) / DPT_Channel_Activation_16.
// Reference: 03_07_02, 8.3.2, page 208.
// Bit n is set if channel n+1 is active, so b0 is channel 1.
type DPT_221010 uint16

func (d DPT_221010) Pack() []byte {
	return packU16(d)
}

func (d *DPT_221010) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_221010) Unit() string {
	return ""
}

// String returns the bits from b15 to b0.
func (d DPT_221010) String() string {
	return fmt.Sprintf("%016b", uint16(d))
}
