// Copyright 2024 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// DPT_21001 represents DPT 21.001 (G) / DPT_StatusGen.
// Reference: 03_07_02, 3.22.1, page 58.
//
//   - b0: OutOfService
//   - b1: Fault
//   - b2: Overridden
//   - b3: InAlarm
//   - b4: AlarmUnAck
type DPT_21001 uint8

func (d DPT_21001) Pack() []byte {
	return packU8(d & 0x1F)
}

func (d *DPT_21001) Unpack(data []byte) error {
	return unpackB8(data, d, 0x1F)
}

func (d DPT_21001) Unit() string {
	return ""
}

// IsValid is necessary because bits 5 to 7 are reserved. Pack sends them as 0.
func (d DPT_21001) IsValid() bool {
	return d&^0x1F == 0
}

// String returns the bits from b4 to b0.
func (d DPT_21001) String() string {
	return fmt.Sprintf("%05b", uint8(d))
}

// DPT_21002 represents DPT 21.002 (System) / DPT_Device_Control.
// Reference: 03_07_02, 3.22.2, page 59.
//
//   - b0: UserStopped
//   - b1: OwnIA
//   - b2: VerifyMode
type DPT_21002 uint8

func (d DPT_21002) Pack() []byte {
	return packU8(d & 0x07)
}

func (d *DPT_21002) Unpack(data []byte) error {
	return unpackB8(data, d, 0x07)
}

func (d DPT_21002) Unit() string {
	return ""
}

// IsValid is necessary because bits 3 to 7 are reserved. Pack sends them as 0.
func (d DPT_21002) IsValid() bool {
	return d&^0x07 == 0
}

// String returns the bits from b2 to b0.
func (d DPT_21002) String() string {
	return fmt.Sprintf("%03b", uint8(d))
}

// DPT_21100 represents DPT 21.100 (HWH) / DPT_ForceSign.
// Reference: 03_07_02, 4.4.1, page 119.
//
//   - b0: ForceRequest
//   - b1: Protection
//   - b2: Oversupply
//   - b3: Overrun
//   - b4: DHWNorm
//   - b5: DHWLegio
//   - b6: RoomHComf
//   - b7: RoomHMax
type DPT_21100 uint8

func (d DPT_21100) Pack() []byte {
	return packU8(d)
}

func (d *DPT_21100) Unpack(data []byte) error {
	return unpackU8(data, d)
}

func (d DPT_21100) Unit() string {
	return ""
}

// String returns the bits from b7 to b0.
func (d DPT_21100) String() string {
	return fmt.Sprintf("%08b", uint8(d))
}

// DPT_21101 represents DPT 21.101 (VAC) / DPT_ForceSignCool.
// Reference: 03_07_02, 4.4.2, page 120.
//
//   - b0: ForceRequest
type DPT_21101 uint8

func (d DPT_21101) Pack() []byte {
	return packU8(d & 0x01)
}

func (d *DPT_21101) Unpack(data []byte) error {
	return unpackB8(data, d, 0x01)
}

func (d DPT_21101) Unit() string {
	return ""
}

// IsValid is necessary because bits 1 to 7 are reserved. Pack sends them as 0.
func (d DPT_21101) IsValid() bool {
	return d&^0x01 == 0
}

// String returns the bits from b0 to b0.
func (d DPT_21101) String() string {
	return fmt.Sprintf("%01b", uint8(d))
}

// DPT_21102 represents DPT 21.102 (HWH) / DPT_StatusRHC.
// Reference: 03_07_02, 4.4.3, page 121.
//
//   - b0: Fault
//   - b1: StatusECO
//   - b2: TempFlowLimit
//   - b3: TempReturnLimit
//   - b4: StatusMorningBoost
//   - b5: StatusStartOptim
//   - b6: StatusStopOptim
//   - b7: SummerMode
type DPT_21102 uint8

func (d DPT_21102) Pack() []byte {
	return packU8(d)
}

func (d *DPT_21102) Unpack(data []byte) error {
	return unpackU8(data, d)
}

func (d DPT_21102) Unit() string {
	return ""
}

// String returns the bits from b7 to b0.
func (d DPT_21102) String() string {
	return fmt.Sprintf("%08b", uint8(d))
}

// DPT_21103 represents DPT 21.103 (DHW control) / DPT_StatusSDHWC.
// Reference: 03_07_02, 4.4.4, page 122.
//
//   - b0: Fault
//   - b1: SDHWLoadActive
//   - b2: SolarLoadSufficient
type DPT_21103 uint8

func (d DPT_21103) Pack() []byte {
	return packU8(d & 0x07)
}

func (d *DPT_21103) Unpack(data []byte) error {
	return unpackB8(data, d, 0x07)
}

func (d DPT_21103) Unit() string {
	return ""
}

// IsValid is necessary because bits 3 to 7 are reserved. Pack sends them as 0.
func (d DPT_21103) IsValid() bool {
	return d&^0x07 == 0
}

// String returns the bits from b2 to b0.
func (d DPT_21103) String() string {
	return fmt.Sprintf("%03b", uint8(d))
}

// DPT_21104 represents DPT 21.104 (HWH) / DPT_FuelTypeSet.
// Reference: 03_07_02, 4.4.5, page 123.
//
//   - b0: Oil
//   - b1: Gas
//   - b2: SolidState
type DPT_21104 uint8

func (d DPT_21104) Pack() []byte {
	return packU8(d & 0x07)
}

func (d *DPT_21104) Unpack(data []byte) error {
	return unpackB8(data, d, 0x07)
}

func (d DPT_21104) Unit() string {
	return ""
}

// IsValid is necessary because bits 3 to 7 are reserved. Pack sends them as 0.
func (d DPT_21104) IsValid() bool {
	return d&^0x07 == 0
}

// String returns the bits from b2 to b0.
func (d DPT_21104) String() string {
	return fmt.Sprintf("%03b", uint8(d))
}

// DPT_21105 represents DPT 21.105 (VAC) / DPT_StatusRCC.
// Reference: 03_07_02, 4.4.6, page 124.
//
//   - b0: Fault
type DPT_21105 uint8

func (d DPT_21105) Pack() []byte {
	return packU8(d & 0x01)
}

func (d *DPT_21105) Unpack(data []byte) error {
	return unpackB8(data, d, 0x01)
}

func (d DPT_21105) Unit() string {
	return ""
}

// IsValid is necessary because bits 1 to 7 are reserved. Pack sends them as 0.
func (d DPT_21105) IsValid() bool {
	return d&^0x01 == 0
}

// String returns the bits from b0 to b0.
func (d DPT_21105) String() string {
	return fmt.Sprintf("%01b", uint8(d))
}

// DPT_21106 represents DPT 21.106 (VAC) / DPT_StatusAHU.
// Reference: 03_07_02, 4.4.7, page 125.
//
//   - b0: Fault
//   - b1: FanActive
//   - b2: Heat
//   - b3: Cool
type DPT_21106 uint8

func (d DPT_21106) Pack() []byte {
	return packU8(d & 0x0F)
}

func (d *DPT_21106) Unpack(data []byte) error {
	return unpackB8(data, d, 0x0F)
}

func (d DPT_21106) Unit() string {
	return ""
}

// IsValid is necessary because bits 4 to 7 are reserved. Pack sends them as 0.
func (d DPT_21106) IsValid() bool {
	return d&^0x0F == 0
}

// String returns the bits from b3 to b0.
func (d DPT_21106) String() string {
	return fmt.Sprintf("%04b", uint8(d))
}

// DPT_21107 represents DPT 21.107 / DPT_CombinedStatus_RTSM.
// Reference: KNX master data. It is not part of 03_07_02 v02.02.01.
//
//   - b0: effective value of the window status
//   - b1: presence status
//   - b2: comfort push button
//   - b3: comfort prolongation by the user
//   - b4: HVAC mode set by the user
type DPT_21107 uint8

func (d DPT_21107) Pack() []byte {
	return packU8(d & 0x1F)
}

func (d *DPT_21107) Unpack(data []byte) error {
	return unpackB8(data, d, 0x1F)
}

func (d DPT_21107) Unit() string {
	return ""
}

// IsValid is necessary because bits 5 to 7 are reserved. Pack sends them as 0.
func (d DPT_21107) IsValid() bool {
	return d&^0x1F == 0
}

// String returns the bits from b4 to b0.
func (d DPT_21107) String() string {
	return fmt.Sprintf("%05b", uint8(d))
}

// DPT_21601 represents DPT 21.601 (Lighting) / DPT_LightActuatorErrorInfo.
// Reference: 03_07_02, 6.4.1, page 180.
//
//   - b0: LoadDetectionError
//   - b1: Undervoltage
//   - b2: Overcurrent
//   - b3: Underload
//   - b4: DefectiveLoad
//   - b5: LampFailure
//   - b6: Overheat
type DPT_21601 uint8

func (d DPT_21601) Pack() []byte {
	return packU8(d & 0x7F)
}

func (d *DPT_21601) Unpack(data []byte) error {
	return unpackB8(data, d, 0x7F)
}

func (d DPT_21601) Unit() string {
	return ""
}

// IsValid is necessary because bit 7 is reserved. Pack sends them as 0.
func (d DPT_21601) IsValid() bool {
	return d&^0x7F == 0
}

// String returns the bits from b6 to b0.
func (d DPT_21601) String() string {
	return fmt.Sprintf("%07b", uint8(d))
}

// DPT_211000 represents DPT 21.1000 (System) / DPT_RF_ModeInfo.
// Reference: 03_07_02, 8.2.1, page 205.
// The standard says for b0 that 0 is not allowed, but also gives {0,1} as its range. This is not checked,
// because a message with 0 is still clear: the mode is not supported.
//
//   - b0: Asynchronous
//   - b1: BiBat Master
//   - b2: BiBat Slave
type DPT_211000 uint8

func (d DPT_211000) Pack() []byte {
	return packU8(d & 0x07)
}

func (d *DPT_211000) Unpack(data []byte) error {
	return unpackB8(data, d, 0x07)
}

func (d DPT_211000) Unit() string {
	return ""
}

// IsValid is necessary because bits 3 to 7 are reserved. Pack sends them as 0.
func (d DPT_211000) IsValid() bool {
	return d&^0x07 == 0
}

// String returns the bits from b2 to b0.
func (d DPT_211000) String() string {
	return fmt.Sprintf("%03b", uint8(d))
}

// DPT_211001 represents DPT 21.1001 (System) / DPT_RF_FilterInfo.
// Reference: 03_07_02, 8.2.2, page 206.
// The KNX master data has the bits in the opposite order. The standard takes precedence.
//
//   - b0: DoA (domain address)
//   - b1: KNX SN (serial number)
//   - b2: DoA and KNX SN
type DPT_211001 uint8

func (d DPT_211001) Pack() []byte {
	return packU8(d & 0x07)
}

func (d *DPT_211001) Unpack(data []byte) error {
	return unpackB8(data, d, 0x07)
}

func (d DPT_211001) Unit() string {
	return ""
}

// IsValid is necessary because bits 3 to 7 are reserved. Pack sends them as 0.
func (d DPT_211001) IsValid() bool {
	return d&^0x07 == 0
}

// String returns the bits from b2 to b0.
func (d DPT_211001) String() string {
	return fmt.Sprintf("%03b", uint8(d))
}

// DPT_211010 represents DPT 21.1010 (System) / DPT_Channel_Activation_8.
// Reference: 03_07_02, 8.2.4, page 207.
// Bit n is set if channel n+1 is active, so b0 is channel 1. The KNX master data has the channels in the
// opposite order. The standard takes precedence.
type DPT_211010 uint8

func (d DPT_211010) Pack() []byte {
	return packU8(d)
}

func (d *DPT_211010) Unpack(data []byte) error {
	return unpackU8(data, d)
}

func (d DPT_211010) Unit() string {
	return ""
}

// String returns the bits from b7 to b0.
func (d DPT_211010) String() string {
	return fmt.Sprintf("%08b", uint8(d))
}
