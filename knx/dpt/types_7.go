// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"fmt"
)

// DPT_7001 represents DPT 7.001 (G) / DPT_Value_2_Ucount.
// Reference: 03_07_02, 3.8.1, page 35.
type DPT_7001 uint16

func (d DPT_7001) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7001) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7001) Unit() string {
	return "pulses"
}

func (d DPT_7001) String() string {
	return fmt.Sprintf("%d pulses", uint16(d))
}

// DPT_7002 represents DPT 7.002 (G) / DPT_TimePeriodMsec.
// Reference: 03_07_02, 3.8.2, page 35.
type DPT_7002 uint16

func (d DPT_7002) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7002) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7002) Unit() string {
	return "ms"
}

func (d DPT_7002) String() string {
	return fmt.Sprintf("%d ms", uint16(d))
}

// DPT_7003 represents DPT 7.003 (G) / DPT_TimePeriod10MSec.
// Reference: 03_07_02, 3.8.2, page 35.
// The value is in milliseconds, with a resolution of 10 ms.
type DPT_7003 float32

func (d DPT_7003) Pack() []byte {
	return packU16(roundU16(float64(d) / 10))
}

func (d *DPT_7003) Unpack(data []byte) error {
	var buf uint16

	err := unpackU16(data, &buf)
	if err == nil {
		*d = (DPT_7003)(float32(buf) * 10)
		return nil
	}

	return err
}

func (d DPT_7003) Unit() string {
	return "ms"
}

func (d DPT_7003) String() string {
	return fmt.Sprintf("%d ms", uint32(d))
}

// IsValid is necessary because 65535 steps of 10 ms can be sent. Pack sends other values as the closest
// limit.
func (d DPT_7003) IsValid() bool {
	return d >= 0 && d <= 655350
}

// DPT_7004 represents DPT 7.004 (G) / DPT_TimePeriod100MSec.
// Reference: 03_07_02, 3.8.2, page 35.
// The value is in milliseconds, with a resolution of 100 ms.
type DPT_7004 float32

func (d DPT_7004) Pack() []byte {
	return packU16(roundU16(float64(d) / 100))
}

func (d *DPT_7004) Unpack(data []byte) error {
	var buf uint16

	err := unpackU16(data, &buf)
	if err == nil {
		*d = (DPT_7004)(float32(buf) * 100)
		return nil
	}

	return err
}

func (d DPT_7004) Unit() string {
	return "ms"
}

func (d DPT_7004) String() string {
	return fmt.Sprintf("%d ms", uint32(d))
}

// IsValid is necessary because 65535 steps of 100 ms can be sent. Pack sends other values as the closest
// limit.
func (d DPT_7004) IsValid() bool {
	return d >= 0 && d <= 6553500
}

// DPT_7005 represents DPT 7.005 (G) / DPT_TimePeriodSec.
// Reference: 03_07_02, 3.8.2, page 35.
type DPT_7005 uint16

func (d DPT_7005) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7005) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7005) Unit() string {
	return "s"
}

func (d DPT_7005) String() string {
	return fmt.Sprintf("%d s", uint16(d))
}

// DPT_7006 represents DPT 7.006 (G) / DPT_TimePeriodMin.
// Reference: 03_07_02, 3.8.2, page 35.
type DPT_7006 uint16

func (d DPT_7006) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7006) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7006) Unit() string {
	return "min"
}

func (d DPT_7006) String() string {
	return fmt.Sprintf("%d min", uint16(d))
}

// DPT_7007 represents DPT 7.007 (G) / DPT_TimePeriodHrs.
// Reference: 03_07_02, 3.8.2, page 35.
type DPT_7007 uint16

func (d DPT_7007) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7007) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7007) Unit() string {
	return "h"
}

func (d DPT_7007) String() string {
	return fmt.Sprintf("%d h", uint16(d))
}

// DPT_7010 represents DPT 7.010 (FB) / DPT_PropDataType.
// Reference: 03_07_02, 3.8.1, page 35.
type DPT_7010 uint16

func (d DPT_7010) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7010) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7010) Unit() string {
	return ""
}

func (d DPT_7010) String() string {
	return fmt.Sprintf("%d", uint16(d))
}

// DPT_7011 represents DPT 7.011 (FB SAB) / DPT_Length_mm.
// Reference: 03_07_02, 3.8.3, page 36.
type DPT_7011 uint16

func (d DPT_7011) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7011) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7011) Unit() string {
	return "mm"
}

func (d DPT_7011) String() string {
	return fmt.Sprintf("%d mm", uint16(d))
}

// DPT_7012 represents DPT 7.012 (FB) / DPT_UElCurrentmA.
// Reference: 03_07_02, 3.8.3, page 36.
type DPT_7012 uint16

func (d DPT_7012) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7012) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7012) Unit() string {
	return "mA"
}

func (d DPT_7012) String() string {
	// no unit for value 0, according to the DPT specification.
	if d == 0 {
		return "0"
	}

	return fmt.Sprintf("%d mA", uint16(d))
}

// DPT_7013 represents DPT 7.013 (FB) / DPT_Brightness.
// Reference: 03_07_02, 3.8.3, page 36.
type DPT_7013 uint16

func (d DPT_7013) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7013) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7013) Unit() string {
	return "lx"
}

func (d DPT_7013) String() string {
	return fmt.Sprintf("%d lx", uint16(d))
}

// DPT_7600 represents DPT 7.600 (FB) / DPT_Absolute_Colour_Temperature.
// Reference: 03_07_02, 6.2, page 175.
type DPT_7600 uint16

func (d DPT_7600) Pack() []byte {
	return packU16(d)
}

func (d *DPT_7600) Unpack(data []byte) error {
	return unpackU16(data, d)
}

func (d DPT_7600) Unit() string {
	return "K"
}

func (d DPT_7600) String() string {
	return fmt.Sprintf("%d K", uint16(d))
}
