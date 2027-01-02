// Copyright 2027 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

// Package dpt converts between the datapoint types (DPT) of KNX and Go.
//
// # References
//
// The comment of each type names its source, for example:
//
//	// DPT_9001 represents DPT 9.001 (G) / DPT_Value_Temp.
//	// Reference: 03_07_02, 3.10, page 39.
//
// This is clause 3.10 on page 39 of the KNX Standard, document 03_07_02 "Datapoint Types", version
// v02.02.01 AS. The few types that it does not contain are taken from the KNX master data
// (knx_master.xml, version 340). The name is the one used by KNX, and the code in brackets is the
// permitted use according to 03_07_02, 1.3.3, page 15. It is left out if KNX does not specify it.
//
//	G        general, without restrictions
//	FB       only within the standard functional blocks that use this type
//	others   only within this application domain, for example HVAC or Metering
//
// # Values that are not valid
//
// Pack cannot return an error. A value that the datapoint type does not support is therefore replaced,
// for example by the closest limit. IsValid tells before whether this is going to happen. It is only
// implemented by types for which the Go type allows more values than the datapoint type, see
// [Validator]. It is missing on purpose for
//
//   - 1.xxx, 2.xxx, 27.001, 232.600, 242.600 and 251.600: all combinations of the fields can be sent.
//   - 4.002, 21.100, 21.102, 21.1010 and 22.1010: no code or bit is reserved.
//   - Integers such as 5.010, 7.001, 12.001 or 13.001: the Go type has exactly the range of the
//     datapoint type.
//   - 14.xxx: these are IEEE 754 numbers like float32, and 03_07_02, 3.15 and 9.4 do not limit their
//     range. The KNX master data limits 14.1200 and 14.1201 to the range of 9.xxx, which has a different
//     encoding. This is most likely a mistake.
//
// Unpack is strict, because a wrong value is worse than none. It returns an error if
//
//   - the length is wrong,
//   - a value is out of range or denotes invalid data,
//   - a reserved bit is set. They have to be 0. For 19.001, the standard tells receivers to check this,
//     see the notes in 03_07_02, 3.20.1. The other types do the same. A bit that is set can mean that
//     the sender uses a different datapoint type.
//
// There are some exceptions. Unpack accepts reserved values of the enumerations 20.xxx, which may get a
// meaning in a later version of the standard, and 7FFFh of 8.001, which can, but does not have to denote
// invalid data. IsValid returns false for both. In 222.xxx and 275.xxx, 7FFFh means that a single setpoint
// is not valid: it becomes NaN, and the others are kept. In 16.000, characters that are not ASCII are
// replaced with a space, because the rest of the text is still useful.
package dpt
