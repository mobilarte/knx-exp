// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"bytes"
	"net"
	"reflect"
	"slices"
	"testing"

	"github.com/mobilarte/knx-exp/knx/cemi"
)

func TestSearchReqExt_Parameters(t *testing.T) {
	addr := &net.UDPAddr{IP: net.IPv4(192, 168, 1, 2), Port: 3671}
	head := []byte{8, 1, 192, 168, 1, 2, 0x0e, 0x57}

	tests := []struct {
		name   string
		params []SearchParameter
		want   []byte
	}{
		{"none", nil, nil},
		{"programming mode", []SearchParameter{SelectProgrammingMode()}, []byte{2, 0x81}},
		{
			"MAC address", []SearchParameter{SelectMACAddress(net.HardwareAddr{1, 2, 3, 4, 5, 6})},
			[]byte{8, 0x82, 1, 2, 3, 4, 5, 6},
		},
		{"service", []SearchParameter{SelectService(ServiceFamilyTypeIPTunnelling, 2)}, []byte{4, 0x83, 4, 2}},
		{
			"even number of DIBs",
			[]SearchParameter{RequestDIBs(DescriptionTypeTunnellingInfo, DescriptionTypeExtendedDeviceInfo)},
			[]byte{4, 4, 7, 8},
		},
		{"odd number of DIBs", []SearchParameter{RequestDIBs(DescriptionTypeTunnellingInfo)}, []byte{4, 4, 7, 0}},
		{
			"several",
			[]SearchParameter{SelectProgrammingMode(), SelectService(ServiceFamilyTypeSecurity, 1)},
			[]byte{2, 0x81, 4, 0x83, 9, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := NewSearchReqExt(addr, tt.params...)
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			data := AllocAndPack(req)
			want := slices.Concat([]byte{6, 16, 2, 0x0b, 0, byte(14 + len(tt.want))}, head, tt.want)

			if !bytes.Equal(data, want) {
				t.Errorf("Got  % x\nwant % x", data, want)
			}

			var got Service
			if _, err := Unpack(want, &got); err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if !reflect.DeepEqual(got, Service(req)) {
				t.Errorf("Got  %+v\nwant %+v", got, req)
			}
		})
	}
}

func TestNewSearchReqExt_InvalidParameters(t *testing.T) {
	addr := &net.UDPAddr{IP: net.IPv4(192, 168, 1, 2), Port: 3671}

	for name, param := range map[string]SearchParameter{
		"no type":             {},
		"unknown type":        {Type: 5},
		"no MAC address":      SelectMACAddress(nil),
		"long MAC address":    SelectMACAddress(make(net.HardwareAddr, 8)),
		"no DIBs":             RequestDIBs(),
		"too many DIBs":       RequestDIBs(make([]DescriptionType, 254)...),
		"incomplete service":  {Type: SearchParameterService, Data: []byte{4}},
		"data for prog. mode": {Type: SearchParameterProgrammingMode, Data: []byte{1}},
	} {
		if _, err := NewSearchReqExt(addr, param); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestSearchReqExt_Malformed(t *testing.T) {
	head := []byte{8, 1, 192, 168, 1, 2, 0x0e, 0x57}

	for _, param := range [][]byte{{2}, {0, 0x81}, {1, 0x81}, {4, 0x83, 4}, {2, 0x81, 3}} {
		if _, err := new(SearchReqExt).Unpack(slices.Concat(head, param)); err == nil {
			t.Errorf("% x: expected an error", param)
		}
	}
}

// Response of an MDT SCN-IP100.03, with a different serial number and different addresses.
func TestSearchResExt_Unpack(t *testing.T) {
	device := slices.Concat(
		[]byte{54, 1, 0x02, 0x00, 0x10, 0x01, 0x00, 0x00, 1, 2, 3, 4, 5, 6, 224, 0, 23, 12, 1, 2, 3, 4, 5, 6},
		[]byte("SCN-IP100.03 IP Router mit Sec"),
	)
	payload := slices.Concat(
		[]byte{8, 1, 192, 168, 1, 10, 0x0e, 0x57},
		device,
		[]byte{14, 2, 2, 2, 3, 2, 4, 2, 5, 2, 7, 2, 9, 1},
		[]byte{8, 8, 0x00, 0x00, 0x00, 0xf0, 0x09, 0x1a},
		[]byte{16, 3, 192, 168, 1, 10, 255, 255, 255, 0, 192, 168, 1, 1, 1, 1},
		[]byte{20, 4, 192, 168, 1, 10, 255, 255, 255, 0, 192, 168, 1, 1, 0, 0, 0, 0, 1, 0},
		[]byte{12, 5, 0x10, 0x01, 0x20, 0x01, 0x20, 0x02, 0x20, 0x03, 0x20, 0x04},
		[]byte{20, 7, 0x00, 0xf0, 0x20, 0x01, 0, 0, 0x20, 0x02, 0, 0, 0x20, 0x03, 0, 0, 0x20, 0x04, 0, 0},
	)
	frame := slices.Concat([]byte{6, 16, 2, 0x0c, 0, byte(6 + len(payload))}, payload)

	var srv Service

	n, err := Unpack(frame, &srv)
	if err != nil || n != uint(len(frame)) {
		t.Fatalf("Consumed %d of %d bytes, error %v", n, len(frame), err)
	}

	res := srv.(*SearchResExt)
	block := &res.DescriptionB

	if res.Control.Address != (Address{192, 168, 1, 10}) || res.Control.Port != 3671 {
		t.Errorf("Wrong control endpoint: %+v", res.Control)
	}

	if block.DeviceHardware.FriendlyName != "SCN-IP100.03 IP Router mit Sec" {
		t.Errorf("Wrong name: %q", block.DeviceHardware.FriendlyName)
	}

	if !slices.Contains(block.SupportedServices.Families, ServiceFamily{ServiceFamilyTypeSecurity, 1}) {
		t.Errorf("Security is missing in %+v", block.SupportedServices.Families)
	}

	wantInfo := ExtendedDeviceInfoDIB{
		Type: DescriptionTypeExtendedDeviceInfo, MaxAPDULength: 240, DeviceDescriptor: 0x091a,
	}
	if block.ExtendedInfo != wantInfo {
		t.Errorf("Got %+v, want %+v", block.ExtendedInfo, wantInfo)
	}

	wantTunnels := TunnellingInfoDIB{
		Type:          DescriptionTypeTunnellingInfo,
		MaxAPDULength: 240,
		Slots: []TunnellingSlot{
			{cemi.NewIndividualAddr3(2, 0, 1), 0}, {cemi.NewIndividualAddr3(2, 0, 2), 0},
			{cemi.NewIndividualAddr3(2, 0, 3), 0}, {cemi.NewIndividualAddr3(2, 0, 4), 0},
		},
	}
	if !reflect.DeepEqual(block.Tunnelling, wantTunnels) {
		t.Errorf("Got %+v, want %+v", block.Tunnelling, wantTunnels)
	}

	if len(block.UnknownBlocks) != 0 || len(block.KnxAddr.KNXAddresses) != 5 {
		t.Errorf("Wrong DIBs: %+v", block)
	}
}

func TestTunnellingSlot_Status(t *testing.T) {
	for _, tt := range []struct {
		status                   uint16
		free, authorised, usable bool
	}{
		{0xffff, true, true, true},
		{0xfff8, false, false, false},
		{0xfff9, true, false, false},
		{0xfffa, false, true, false},
		{0xfffc, false, false, true},
	} {
		slot := TunnellingSlot{Status: tt.status}
		if slot.Free() != tt.free || slot.Authorised() != tt.authorised || slot.Usable() != tt.usable {
			t.Errorf("%#x: got free %t, authorised %t, usable %t",
				tt.status, slot.Free(), slot.Authorised(), slot.Usable())
		}
	}
}

// The new DIBs are optional, so malformed ones must be skipped without leaving anything behind.
func TestDescriptionBlock_MalformedExtendedDIBs(t *testing.T) {
	services := []byte{4, 2, 2, 2}

	for _, dib := range [][]byte{
		{2, 8}, {7, 8, 0, 0, 0, 0xf0, 9}, {2, 7}, {3, 7, 0}, {6, 7, 0, 0xf0, 0x20, 1},
		{11, 7, 0, 0xf0, 0x20, 1, 0, 0, 0x20, 2, 0},
	} {
		var block DescriptionBlock
		if _, err := block.Unpack(slices.Concat(dib, services)); err != nil {
			t.Errorf("% x: unexpected error %v", dib, err)
		}

		if len(block.SupportedServices.Families) != 1 || block.ExtendedInfo != (ExtendedDeviceInfoDIB{}) ||
			block.Tunnelling.Type != 0 || len(block.Tunnelling.Slots) != 0 {
			t.Errorf("% x: got %+v", dib, block)
		}
	}

	// Additional data is allowed.
	var block DescriptionBlock

	_, err := block.Unpack([]byte{10, 8, 1, 0, 0, 0xf0, 9, 0x1a, 1, 2})
	if err != nil || block.ExtendedInfo.MediumStatus != 1 {
		t.Errorf("Got %+v and error %v", block.ExtendedInfo, err)
	}
}
