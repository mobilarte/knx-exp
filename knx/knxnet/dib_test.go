// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"bytes"
	"slices"
	"testing"
)

func TestDescriptionBlock_ManufacturerData(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want [][]byte
	}{
		{"no data", []byte{2, 0xfe}, nil},
		{"one byte", []byte{3, 0xfe, 1}, [][]byte{{1}}},
		{"two bytes", []byte{4, 0xfe, 1, 2}, [][]byte{{1, 2}}},
		{"two blocks", []byte{6, 0xfe, 1, 2, 3, 4, 3, 0xfe, 5}, [][]byte{{1, 2, 3, 4}, {5}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var block DescriptionBlock

			n, err := block.Unpack(tt.data)
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if n != uint(len(tt.data)) {
				t.Errorf("Consumed %d bytes, want %d", n, len(tt.data))
			}

			if len(block.UnknownBlocks) != len(tt.want) {
				t.Fatalf("Got %d blocks, want %d", len(block.UnknownBlocks), len(tt.want))
			}

			for i, want := range tt.want {
				if !bytes.Equal(block.UnknownBlocks[i].Data, want) {
					t.Errorf("Block %d: got %v, want %v", i, block.UnknownBlocks[i].Data, want)
				}
			}
		})
	}
}

// Known DIBs that are optional are skipped if their length is unexpected.
func TestDescriptionBlock_SkipsMalformedDIBs(t *testing.T) {
	services := []byte{4, 2, 2, 1}
	current := AllocAndPack(&DescriptionRes{CurConfig: CurConfigDIB{
		Type: DescriptionTypeIPCurrentConfig, IpAddress: Address{10, 0, 0, 1},
	}})
	current = current[len(current)-20:]

	tests := []struct {
		name string
		dib  []byte
	}{
		{"IP configuration without data", []byte{2, 3}},
		{"short IP configuration", []byte{3, 3, 0x2a}},
		{"long IP configuration", append([]byte{18, 3}, make([]byte, 16)...)},
		{"short current configuration", []byte{4, 4, 1, 2}},
		{"half a KNX address", []byte{5, 5, 0x11, 1, 0x11}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := slices.Concat(tt.dib, services, current)
			if tt.dib[1] == 4 {
				data = slices.Concat(tt.dib, services)
			}

			var block DescriptionBlock

			n, err := block.Unpack(data)
			if err != nil || n != uint(len(data)) {
				t.Fatalf("Got %d bytes and error %v, want %d bytes", n, err, len(data))
			}

			if len(block.SupportedServices.Families) != 1 {
				t.Errorf("Got services %+v, want one", block.SupportedServices)
			}

			if tt.dib[1] != 4 && block.CurConfig.IpAddress != (Address{10, 0, 0, 1}) {
				t.Errorf("Wrong current configuration: %+v", block.CurConfig)
			}

			// Nothing of the malformed DIB may be left, otherwise it would count as present.
			if block.IpConfig != (IpConfigDIB{}) || block.KnxAddr.Type != 0 || len(block.KnxAddr.KNXAddresses) != 0 ||
				(tt.dib[1] == 4 && block.CurConfig != (CurConfigDIB{})) {
				t.Errorf("Malformed DIB has been used: %+v", block)
			}
		})
	}
}

func TestDescriptionBlock_RejectsMalformedMandatoryDIBs(t *testing.T) {
	for _, data := range [][]byte{
		{4, 1, 2, 0},
		{3, 2, 2},
	} {
		var block DescriptionBlock
		if _, err := block.Unpack(data); err == nil {
			t.Errorf("% x: expected an error", data)
		}
	}
}

// A request to change the configuration must not lose a part of it.
func TestBasicConfigurationReq_RejectsMalformedDIB(t *testing.T) {
	var req BasicConfigurationReq

	data := []byte{8, byte(UDP4), 192, 168, 1, 2, 0x0e, 0x57, 2, 1, 3, 3, 0x2a}
	if _, err := req.Unpack(data); err == nil {
		t.Error("Expected an error")
	}
}

// FuzzUnpack makes sure that no packet from the network can cause a panic, neither when it is
// unpacked nor when the result is packed again.
func FuzzUnpack(f *testing.F) {
	f.Add([]byte{6, 16, 2, 4, 0, 9, 3, 0xfe, 0})
	f.Add(AllocAndPack(&ConnReq{Layer: TunnelLayerData}))
	f.Add(AllocAndPack(&ConnRes{Channel: 1}))
	f.Add([]byte{6, 16, 5, 0x30, 0, 17, 0x29, 0, 0xbc, 0xe0, 0, 0, 0x0a, 3, 1, 0, 0x81})

	// Cover the remaining services.
	for _, id := range []ServiceID{
		SearchReqService, SearchResService, DescrReqService, DescrResService,
		SearchReqExtService, SearchResExtService,
		ConnStateReqService, ConnStateResService, DiscReqService, DiscResService,
		TunnelReqService, TunnelResService, RoutingLostService, RoutingBusyService,
		TunnelFeatureGetService, TunnelFeatureResService, TunnelFeatureSetService, TunnelFeatureInfoService,
		DiagnosticReqService, DiagnosticResService, BasicConfReqService,
		SecureWrapperService, SessionReqService, SessionResService, SessionAuthService, SessionStatusService,
		TimerNotifyService,
	} {
		f.Add([]byte{6, 16, byte(id >> 8), byte(id), 0, 10, 4, 1, 0, 0})
	}

	for _, tt := range packTests() {
		f.Add(AllocAndPack(tt.srv))
	}

	for _, tt := range serviceTests() {
		f.Add(AllocAndPack(tt.srv))
	}

	f.Fuzz(func(_ *testing.T, data []byte) {
		// Fix the total length, otherwise most inputs are rejected right away.
		if len(data) >= 6 && len(data) <= 0xffff {
			data = bytes.Clone(data)
			data[4], data[5] = byte(len(data)>>8), byte(len(data))
		}

		var srv Service

		if _, err := Unpack(data, &srv); err != nil {
			return
		}

		// Whatever has been received can be sent.
		if packable, ok := srv.(ServicePackable); ok {
			_ = AllocAndPack(packable)
		}
	})
}
