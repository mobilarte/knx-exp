// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"bytes"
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
		ConnStateReqService, ConnStateResService, DiscReqService, DiscResService,
		TunnelReqService, TunnelResService, RoutingLostService, RoutingBusyService,
		DiagnosticReqService, DiagnosticResService, BasicConfReqService,
	} {
		f.Add([]byte{6, 16, byte(id >> 8), byte(id), 0, 10, 4, 1, 0, 0})
	}

	for _, tt := range packTests() {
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
