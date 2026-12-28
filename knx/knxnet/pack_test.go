// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"bytes"
	"net"
	"reflect"
	"testing"

	"github.com/mobilarte/knx-exp/knx/cemi"
)

type packTest struct {
	name string
	srv  ServicePackable
	// Expected service payload without the DIBs.
	prefix []byte
}

// packTests returns messages that contain DIBs or selectors. The layout is that of Wireshark's
// KNXnet/IP dissector.
func packTests() []packTest {
	mac := net.HardwareAddr{1, 2, 3, 4, 5, 6}
	host := HostInfo{Protocol: UDP4, Address: Address{192, 168, 1, 2}, Port: 3671}
	hostData := []byte{8, 1, 192, 168, 1, 2, 0x0e, 0x57}
	progSelector := Selector{Length: 2, SelectorType: PrgModeSelector}
	macSelector := Selector{Length: 8, SelectorType: MACSelector, MACAddress: mac}
	macData := []byte{8, 2, 1, 2, 3, 4, 5, 6}
	ipConfig := IpConfigDIB{
		Type:           DescriptionTypeIPConfig,
		IpAddress:      Address{192, 168, 1, 10},
		SubnetMask:     Address{255, 255, 255, 0},
		DefaultGateway: Address{192, 168, 1, 1},
		IPCapabilities: 1,
		IPAssignment:   2,
	}

	short := DescriptionBlock{
		DeviceHardware: DeviceInformationBlock{
			Type:                    DescriptionTypeDeviceInfo,
			Medium:                  KNXMediumTP1,
			Source:                  0x1101,
			SerialNumber:            DeviceSerialNumber{9, 8, 7, 6, 5, 4},
			RoutingMulticastAddress: Address{224, 0, 23, 12},
			HardwareAddr:            mac,
			FriendlyName:            "Gerät",
		},
		SupportedServices: SupportedServicesDIB{
			Type:     DescriptionTypeSupportedServiceFamilies,
			Families: []ServiceFamily{{ServiceFamilyTypeIPCore, 1}, {ServiceFamilyTypeIPTunnelling, 2}},
		},
	}

	full := short
	full.IpConfig = ipConfig
	full.CurConfig = CurConfigDIB{
		Type:       DescriptionTypeIPCurrentConfig,
		IpAddress:  Address{192, 168, 1, 10},
		DHCPServer: Address{192, 168, 1, 3},
	}
	full.KnxAddr = KnxAddrDIB{
		Type:         DescriptionTypeKNXAddresses,
		KNXAddresses: []cemi.IndividualAddr{0x1101, 0x1102},
	}
	full.UnknownBlocks = []UnknownDescriptionBlock{
		{Type: DescriptionTypeManufacturerData, Data: []byte{1, 2, 3, 4}},
	}

	// Diagnostic responses do not need to contain the device information.
	config := DescriptionBlock{IpConfig: full.IpConfig, CurConfig: full.CurConfig, KnxAddr: full.KnxAddr}
	description := DescriptionRes(full)

	return []packTest{
		{"search response", &SearchRes{Control: host, DescriptionB: short}, hostData},
		{"description response", &description, nil},
		{"diagnostic request, prog mode", &DiagnosticReq{host, progSelector}, append(bytes.Clone(hostData), 2, 1)},
		{"diagnostic request, MAC", &DiagnosticReq{host, macSelector}, append(bytes.Clone(hostData), macData...)},
		{"diagnostic response, prog mode", &DiagnosticRes{progSelector, full}, []byte{2, 1}},
		{"diagnostic response, MAC", &DiagnosticRes{macSelector, config}, macData},
		{
			"configuration request", &BasicConfigurationReq{host, macSelector, ipConfig},
			append(bytes.Clone(hostData), macData...),
		},
		{
			"configuration request, no DIB", &BasicConfigurationReq{HostInfo: host, Selector: progSelector},
			append(bytes.Clone(hostData), 2, 1),
		},
	}
}

func TestPack_RoundTrip(t *testing.T) {
	for _, tt := range packTests() {
		t.Run(tt.name, func(t *testing.T) {
			data := AllocAndPack(tt.srv)

			if !bytes.HasPrefix(data[6:], tt.prefix) {
				t.Errorf("Got payload % x, want prefix % x", data[6:], tt.prefix)
			}

			var got Service

			n, err := Unpack(data, &got)
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if n != uint(len(data)) {
				t.Errorf("Consumed %d of %d bytes", n, len(data))
			}

			if !reflect.DeepEqual(got, Service(tt.srv)) {
				t.Errorf("Got  %+v\nwant %+v", got, tt.srv)
			}
		})
	}
}

// Hand-written frame, independent of Pack.
func TestDiagnosticRes_Unpack(t *testing.T) {
	data := []byte{
		6, 16, 0x07, 0x41, 0, 36,
		8, 2, 1, 2, 3, 4, 5, 6, // MAC selector
		16, 3, 192, 168, 1, 10, 255, 255, 255, 0, 192, 168, 1, 1, 1, 2, // IP configuration
		6, 5, 0x11, 0x01, 0x11, 0x02, // KNX addresses
	}

	var srv Service
	if _, err := Unpack(data, &srv); err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	res := srv.(*DiagnosticRes)

	if res.SelectorType != MACSelector || !bytes.Equal(res.MACAddress, []byte{1, 2, 3, 4, 5, 6}) {
		t.Errorf("Wrong selector: %+v", res.Selector)
	}

	if want := (Address{192, 168, 1, 10}); res.IpConfig.IpAddress != want {
		t.Errorf("Got address %v, want %v", res.IpConfig.IpAddress, want)
	}

	if len(res.KnxAddr.KNXAddresses) != 2 || len(res.SupportedServices.Families) != 0 {
		t.Errorf("Wrong DIBs: %+v", res.DescriptionBlock)
	}
}

// Messages without any field set must not panic and contain the mandatory DIBs.
func TestPack_ZeroValues(t *testing.T) {
	tests := []struct {
		srv  ServicePackable
		size int
	}{
		{&SearchRes{}, 6 + 8 + 54 + 2},
		{&DescriptionRes{}, 6 + 54 + 2},
		{&DiagnosticReq{}, 6 + 8 + 2},
		{&DiagnosticRes{}, 6 + 2},
		{&BasicConfigurationReq{}, 6 + 8 + 2},
	}

	for _, tt := range tests {
		data := AllocAndPack(tt.srv)
		if len(data) != tt.size {
			t.Errorf("%T: got %d bytes, want %d", tt.srv, len(data), tt.size)
		}

		var srv Service
		if _, err := Unpack(data, &srv); err != nil {
			t.Errorf("%T: %v", tt.srv, err)
		}
	}
}
