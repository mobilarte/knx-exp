// Copyright 2024 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import "fmt"

// DPT_2001 represents DPT 2.001 (G) / DPT_Switch_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2001 struct {
	Control bool
	Value   bool
}

func (d DPT_2001) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2001) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2001) Unit() string {
	return ""
}

func (d DPT_2001) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2002 represents DPT 2.002 (G) / DPT_Bool_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2002 struct {
	Control bool
	Value   bool
}

func (d DPT_2002) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2002) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2002) Unit() string {
	return ""
}

func (d DPT_2002) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2003 represents DPT 2.003 (FB) / DPT_Enable_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2003 struct {
	Control bool
	Value   bool
}

func (d DPT_2003) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2003) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2003) Unit() string {
	return ""
}

func (d DPT_2003) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2004 represents DPT 2.004 (FB) / DPT_Ramp_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2004 struct {
	Control bool
	Value   bool
}

func (d DPT_2004) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2004) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2004) Unit() string {
	return ""
}

func (d DPT_2004) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2005 represents DPT 2.005 (FB) / DPT_Alarm_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2005 struct {
	Control bool
	Value   bool
}

func (d DPT_2005) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2005) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2005) Unit() string {
	return ""
}

func (d DPT_2005) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2006 represents DPT 2.006 (FB) / DPT_BinaryValue_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2006 struct {
	Control bool
	Value   bool
}

func (d DPT_2006) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2006) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2006) Unit() string {
	return ""
}

func (d DPT_2006) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2007 represents DPT 2.007 (FB) / DPT_Step_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2007 struct {
	Control bool
	Value   bool
}

func (d DPT_2007) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2007) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2007) Unit() string {
	return ""
}

func (d DPT_2007) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2008 represents DPT 2.008 (FB) / DPT_Direction1_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2008 struct {
	Control bool
	Value   bool
}

func (d DPT_2008) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2008) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2008) Unit() string {
	return ""
}

func (d DPT_2008) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2009 represents DPT 2.009 (FB) / DPT_Direction2_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2009 struct {
	Control bool
	Value   bool
}

func (d DPT_2009) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2009) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2009) Unit() string {
	return ""
}

func (d DPT_2009) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2010 represents DPT 2.010 (FB) / DPT_Start_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2010 struct {
	Control bool
	Value   bool
}

func (d DPT_2010) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2010) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2010) Unit() string {
	return ""
}

func (d DPT_2010) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2011 represents DPT 2.011 (FB) / DPT_State_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2011 struct {
	Control bool
	Value   bool
}

func (d DPT_2011) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2011) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2011) Unit() string {
	return ""
}

func (d DPT_2011) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}

// DPT_2012 represents DPT 2.012 (FB) / DPT_Invert_Control.
// Reference: 03_07_02, 3.2, page 28.
type DPT_2012 struct {
	Control bool
	Value   bool
}

func (d DPT_2012) Pack() []byte {
	return packB2(d.Control, d.Value)
}

func (d *DPT_2012) Unpack(data []byte) error {
	return unpackB2(data, &d.Control, &d.Value)
}

func (d DPT_2012) Unit() string {
	return ""
}

func (d DPT_2012) String() string {
	return fmt.Sprintf("c=%t, v=%t", d.Control, d.Value)
}
