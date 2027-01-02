// Copyright 2024 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"fmt"
	"math"
)

// DPT_8001 represents DPT 8.001 (G) / DPT_Value_2_Count.
// Reference: 03_07_02, 3.9.1, page 37.
type DPT_8001 int16

func (d DPT_8001) Pack() []byte {
	return packV16(d)
}

func (d *DPT_8001) Unpack(data []byte) error {
	return unpackV16(data, d)
}

func (d DPT_8001) Unit() string {
	return "pulses"
}

// IsValid is false for 7FFFh. According to the footnote of this type in 03_07_02, this value can, but does
// not have to denote invalid data. Unpack therefore accepts it. The footnote names DPT_Value_2_Ucount,
// which is most likely a mistake.
func (d DPT_8001) IsValid() bool {
	return int16(d) != 0x7FFF
}

func (d DPT_8001) String() string {
	return fmt.Sprintf("%d pulses", d)
}

// DPT_8002 represents DPT 8.002 (G) / DPT_DeltaTimeMsec.
// Reference: 03_07_02, 3.9.2, page 37.
type DPT_8002 int16

func (d DPT_8002) Pack() []byte {
	return packV16(d)
}

func (d *DPT_8002) Unpack(data []byte) error {
	return unpackV16(data, d)
}

func (d DPT_8002) Unit() string {
	return "ms"
}

func (d DPT_8002) String() string {
	return fmt.Sprintf("%d ms", d)
}

// DPT_8003 represents DPT 8.003 (G) / DPT_DeltaTime10Msec.
// Reference: 03_07_02, 3.9.2, page 37.
// The value is in milliseconds, with a resolution of 10 ms.
type DPT_8003 float32

func (d DPT_8003) Pack() []byte {
	return packV16(roundV16(float64(d) / 10))
}

func (d *DPT_8003) Unpack(data []byte) error {
	var value int16

	if err := unpackV16(data, &value); err != nil {
		return err
	}

	*d = DPT_8003(float32(value) * 10)

	return nil
}

func (d DPT_8003) Unit() string {
	return "ms"
}

// IsValid is necessary because -32768 to 32767 steps of 10 ms can be sent. Pack sends other values as the
// closest limit.
func (d DPT_8003) IsValid() bool {
	return d >= -327680 && d <= 327670
}

func (d DPT_8003) String() string {
	return fmt.Sprintf("%.0f ms", float32(d))
}

// DPT_8004 represents DPT 8.004 (G) / DPT_DeltaTime100Msec.
// Reference: 03_07_02, 3.9.2, page 37.
// The value is in milliseconds, with a resolution of 100 ms.
type DPT_8004 float32

func (d DPT_8004) Pack() []byte {
	return packV16(roundV16(float64(d) / 100))
}

func (d *DPT_8004) Unpack(data []byte) error {
	var value int16

	if err := unpackV16(data, &value); err != nil {
		return err
	}

	*d = DPT_8004(float32(value) * 100)

	return nil
}

func (d DPT_8004) Unit() string {
	return "ms"
}

// IsValid is necessary because -32768 to 32767 steps of 100 ms can be sent. Pack sends other values as the
// closest limit.
func (d DPT_8004) IsValid() bool {
	return d >= -3276800 && d <= 3276700
}

func (d DPT_8004) String() string {
	return fmt.Sprintf("%.0f ms", float32(d))
}

// DPT_8005 represents DPT 8.005 (G) / DPT_DeltaTimeSec.
// Reference: 03_07_02, 3.9.2, page 37.
type DPT_8005 int16

func (d DPT_8005) Pack() []byte {
	return packV16(d)
}

func (d *DPT_8005) Unpack(data []byte) error {
	return unpackV16(data, d)
}

func (d DPT_8005) Unit() string {
	return "s"
}

func (d DPT_8005) String() string {
	return fmt.Sprintf("%d s", d)
}

// DPT_8006 represents DPT 8.006 (G) / DPT_DeltaTimeMin.
// Reference: 03_07_02, 3.9.2, page 37.
type DPT_8006 int16

func (d DPT_8006) Pack() []byte {
	return packV16(d)
}

func (d *DPT_8006) Unpack(data []byte) error {
	return unpackV16(data, d)
}

func (d DPT_8006) Unit() string {
	return "min"
}

func (d DPT_8006) String() string {
	return fmt.Sprintf("%d min", d)
}

// DPT_8007 represents DPT 8.007 (G) / DPT_DeltaTimeHrs.
// Reference: 03_07_02, 3.9.2, page 37.
type DPT_8007 int16

func (d DPT_8007) Pack() []byte {
	return packV16(d)
}

func (d *DPT_8007) Unpack(data []byte) error {
	return unpackV16(data, d)
}

func (d DPT_8007) Unit() string {
	return "h"
}

func (d DPT_8007) String() string {
	return fmt.Sprintf("%d h", d)
}

// DPT_8010 represents DPT 8.010 (G) / DPT_Percent_V16.
// Reference: 03_07_02, 3.9.1, page 37.
// The encoded value 0x7FFF (327.67 %) denotes invalid data, which leaves 327.66 % as the largest
// value. NaN is sent as invalid data.
type DPT_8010 float64

func (d DPT_8010) Pack() []byte {
	if math.IsNaN(float64(d)) {
		return packV16(int16(math.MaxInt16))
	}

	return packV16(min(roundV16(float64(d)*100), math.MaxInt16-1))
}

func (d *DPT_8010) Unpack(data []byte) error {
	var b int16

	err := unpackV16(data, &b)
	if err != nil {
		return err
	}

	if b == math.MaxInt16 {
		return ErrInvalidData
	}

	*d = DPT_8010(float64(b) / 100)

	return nil
}

func (d DPT_8010) Unit() string {
	return "%"
}

// IsValid is necessary because Pack sends other values as the closest limit, and NaN as invalid data. 7FFFh
// (327.67 %) shall always denote invalid data, unlike for DPT 8.001.
func (d DPT_8010) IsValid() bool {
	return float64(d) >= -327.68 && float64(d) <= 327.66
}

func (d DPT_8010) String() string {
	return fmt.Sprintf("%.2f %%", d)
}

// DPT_8011 represents DPT 8.011 (FB SAB) / DPT_Rotation_Angle.
// Reference: 03_07_02, 3.9.3, page 38.
type DPT_8011 int16

func (d DPT_8011) Pack() []byte {
	return packV16(int16(d))
}

func (d *DPT_8011) Unpack(data []byte) error {
	return unpackV16(data, (*int16)(d))
}

func (d DPT_8011) Unit() string {
	return "°"
}

func (d DPT_8011) String() string {
	return fmt.Sprintf("%d°", int16(d))
}

// DPT_8012 represents DPT 8.012 (FB) / DPT_Length_m.
// Reference: 03_07_02, 3.9.3, page 38.
type DPT_8012 int16

func (d DPT_8012) Pack() []byte {
	return packV16(d)
}

func (d *DPT_8012) Unpack(data []byte) error {
	return unpackV16(data, d)
}

func (d DPT_8012) Unit() string {
	return "m"
}

func (d DPT_8012) String() string {
	return fmt.Sprintf("%d m", d)
}
