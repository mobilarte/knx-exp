// Licensed under the MIT license which can be found in the LICENSE file.

package knxnet

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
)

type serviceTest struct {
	name string
	srv  ServicePackable
	// Complete service payload, written by hand. An error that Pack and Unpack have in common would
	// not be noticed otherwise.
	payload []byte
	// Number of bytes at the end that Unpack ignores.
	ignored uint
}

// serviceTests returns messages of the services that contain neither DIBs nor selectors. See packTests
// for the others.
func serviceTests() []serviceTest {
	udp := HostInfo{Protocol: UDP4, Address: Address{192, 168, 1, 2}, Port: 3671}
	udpData := []byte{8, 1, 192, 168, 1, 2, 0x0e, 0x57}
	tcp := HostInfo{Protocol: TCP4}
	tcpData := []byte{8, 2, 0, 0, 0, 0, 0, 0}

	// Switches on 1/2/3, sent by 1.1.10.
	ldata := cemi.LData{
		Control1:    0xbc,
		Control2:    0xe0,
		Source:      cemi.NewIndividualAddr3(1, 1, 10),
		Destination: uint16(cemi.NewGroupAddr3(1, 2, 3)),
		Data:        &cemi.AppData{Command: cemi.GroupValueWrite, Data: []byte{1}},
	}
	ldataData := []byte{0, 0xbc, 0xe0, 0x11, 0x0a, 0x0a, 0x03, 1, 0, 0x81}

	// Additional info, numbered, and more than one byte of data.
	long := ldata
	long.Info = cemi.Info{3, 2, 0xaa, 0xbb}
	long.Data = &cemi.AppData{
		Numbered: true, SeqNumber: 5, Command: cemi.MemoryWrite, Data: []byte{0x21, 0xff, 0x80},
	}
	longData := []byte{4, 3, 2, 0xaa, 0xbb, 0xbc, 0xe0, 0x11, 0x0a, 0x0a, 0x03, 3, 0x56, 0xa1, 0xff, 0x80}

	control := ldata
	control.Data = &cemi.ControlData{Numbered: true, SeqNumber: 5, Command: 2}
	controlData := []byte{0, 0xbc, 0xe0, 0x11, 0x0a, 0x0a, 0x03, 0, 0xd6}

	raw := []byte{0xde, 0xad, 0xbe}
	busmon := cemi.LBusmonInd(raw)

	tunnelReq := func(payload cemi.Message) *TunnelReq {
		return &TunnelReq{Channel: 7, SeqNumber: 200, Payload: payload}
	}
	tunnelData := func(code byte, data []byte) []byte {
		return slices.Concat([]byte{4, 7, 200, 0, code}, data)
	}

	return []serviceTest{
		{"search request", &SearchReq{udp}, udpData, 0},
		{"description request", &DescriptionReq{udp}, udpData, 0},
		{
			"connection request", &ConnReq{Control: udp, Tunnel: tcp, Layer: TunnelLayerBusmon},
			slices.Concat(udpData, tcpData, []byte{4, 4, 0x80, 0}), 0,
		},
		{
			"connection request, address",
			&ConnReq{Control: udp, Tunnel: tcp, Layer: TunnelLayerData, IndividualAddr: 0x11fa},
			slices.Concat(udpData, tcpData, []byte{6, 4, 2, 0, 0x11, 0xfa}), 0,
		},
		{
			"connection response", &ConnRes{Channel: 7, Control: udp, IndividualAddr: 0x11fa},
			slices.Concat([]byte{7, 0}, udpData, []byte{4, 4, 0x11, 0xfa}), 0,
		},
		{"connection response, busy", &ConnRes{Status: ErrNoMoreConnections}, []byte{0, 0x24}, 0},
		{
			"connection state request", &ConnStateReq{Channel: 7, Status: 1, Control: udp},
			slices.Concat([]byte{7, 1}, udpData), 0,
		},
		{"connection state response", &ConnStateRes{Channel: 7, Status: ErrConnectionID}, []byte{7, 0x21}, 0},
		{
			"disconnect request", &DiscReq{Channel: 7, Status: 1, Control: udp},
			slices.Concat([]byte{7, 1}, udpData), 0,
		},
		{"disconnect response", &DiscRes{Channel: 7, Status: ErrConnectionID}, []byte{7, 0x21}, 0},

		{"tunnel request, L_Data.req", tunnelReq(&cemi.LDataReq{LData: ldata}), tunnelData(0x11, ldataData), 0},
		{"tunnel request, L_Data.con", tunnelReq(&cemi.LDataCon{LData: long}), tunnelData(0x2e, longData), 0},
		{"tunnel request, L_Data.ind", tunnelReq(&cemi.LDataInd{LData: control}), tunnelData(0x29, controlData), 0},
		{"tunnel request, L_Raw.req", tunnelReq(&cemi.LRawReq{LRaw: raw}), tunnelData(0x10, raw), 0},
		{"tunnel request, L_Raw.con", tunnelReq(&cemi.LRawCon{LRaw: raw}), tunnelData(0x2f, raw), 0},
		{"tunnel request, L_Raw.ind", tunnelReq(&cemi.LRawInd{LRaw: raw}), tunnelData(0x2d, raw), 0},
		{"tunnel request, L_Busmon.ind", tunnelReq(&busmon), tunnelData(0x2b, raw), 0},
		{
			"tunnel request, unsupported", tunnelReq(&cemi.UnsupportedMessage{Code: 0x13, Data: raw}),
			tunnelData(0x13, raw), 0,
		},
		{
			"tunnel response", &TunnelRes{Channel: 7, SeqNumber: 200, Status: ErrSequenceNumber},
			[]byte{4, 7, 200, 4}, 0,
		},
		{
			"secure wrapper",
			&SecureWrapper{
				SessionID: 0x0102, Sequence: 0x030405060708, SerialNumber: [6]byte{1, 2, 3, 4, 5, 6}, Tag: 0x0a0b,
				Data: []byte{11, 12, 13, 14, 15, 16, 17}, MAC: [16]byte{21, 15: 22},
			},
			[]byte{
				1, 2, 3, 4, 5, 6, 7, 8, 1, 2, 3, 4, 5, 6, 0x0a, 0x0b, 11, 12, 13, 14, 15, 16, 17,
				21, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 22,
			}, 0,
		},
		{
			"session request", &SessionReq{Control: tcp, PublicKey: [32]byte{1, 31: 2}},
			slices.Concat(tcpData, []byte{1}, make([]byte, 30), []byte{2}), 0,
		},
		{
			"session response",
			&SessionRes{SessionID: 0x0102, PublicKey: [32]byte{1, 31: 2}, MAC: [16]byte{3, 15: 4}},
			slices.Concat([]byte{1, 2, 1}, make([]byte, 30), []byte{2, 3}, make([]byte, 14), []byte{4}), 0,
		},
		{
			"session authenticate", &SessionAuth{UserID: 2, MAC: [16]byte{3, 15: 4}},
			slices.Concat([]byte{0, 2, 3}, make([]byte, 14), []byte{4}), 0,
		},
		{"session status", &SessionStatus{Status: SessionClosed}, []byte{5, 0}, 0},
		{
			"timer notify",
			&TimerNotify{
				Time: 0x010203040506, SerialNumber: [6]byte{11, 12, 13, 14, 15, 16}, Tag: 0x1718,
				MAC: [16]byte{21, 15: 22},
			},
			slices.Concat([]byte{1, 2, 3, 4, 5, 6, 11, 12, 13, 14, 15, 16, 0x17, 0x18, 21}, make([]byte, 14), []byte{22}), 0,
		},
		{
			"tunnel feature get",
			&TunnelFeatureGet{Channel: 1, SeqNumber: 23, Feature: FeatureBusConnectionStatus},
			[]byte{4, 1, 23, 0, 3, 0}, 0,
		},
		{
			"tunnel feature response",
			&TunnelFeatureRes{Channel: 1, SeqNumber: 23, Feature: FeatureMaxAPDULength, Value: []byte{0, 240}},
			[]byte{4, 1, 23, 0, 7, 0, 0, 240}, 0,
		},
		{
			"tunnel feature error",
			&TunnelFeatureRes{Channel: 1, SeqNumber: 23, Feature: 0x42, Code: ReturnAddressVoid},
			[]byte{4, 1, 23, 0, 0x42, 0xfd}, 0,
		},
		{
			"tunnel feature set",
			&TunnelFeatureSet{Channel: 1, SeqNumber: 23, Feature: FeatureInfoServiceEnable, Value: []byte{1}},
			[]byte{4, 1, 23, 0, 8, 0, 1}, 0,
		},
		{
			"tunnel feature info",
			&TunnelFeatureInfo{
				Channel: 1, SeqNumber: 23, Feature: FeatureIndividualAddress, Value: []byte{0x20, 0x02},
			},
			[]byte{4, 1, 23, 0, 6, 0, 0x20, 0x02}, 0,
		},

		{
			"routing indication", &RoutingInd{Payload: &cemi.LDataInd{LData: ldata}},
			slices.Concat([]byte{0x29}, ldataData), 0,
		},
		{"routing lost", &RoutingLost{Status: DeviceStateIPError, Count: 0x0102}, []byte{4, 2, 1, 2}, 0},
		{
			"routing busy", &RoutingBusy{Status: DeviceStateKNXError, WaitTime: 300 * time.Millisecond, Control: 0x0304},
			[]byte{6, 1, 0x01, 0x2c, 3, 4}, 0,
		},

		{"unknown service", &UnknownService{service: 0x0310, Data: raw}, raw, 0},
	}
}

func TestService_RoundTrip(t *testing.T) {
	for _, tt := range serviceTests() {
		t.Run(tt.name, func(t *testing.T) {
			id, size := tt.srv.Service(), len(tt.payload)+6
			want := slices.Concat([]byte{6, 16, byte(id >> 8), byte(id), 0, byte(size)}, tt.payload)

			if data := AllocAndPack(tt.srv); !bytes.Equal(data, want) {
				t.Errorf("Got  % x\nwant % x", data, want)
			}

			// A buffer may contain old data.
			buffer := bytes.Repeat([]byte{0xff}, size)
			if Pack(buffer, tt.srv); !bytes.Equal(buffer, want) {
				t.Errorf("Used buffer: got  % x\nwant % x", buffer, want)
			}

			var got Service

			n, err := Unpack(want, &got)
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if n+tt.ignored != uint(len(want)) {
				t.Errorf("Consumed %d of %d bytes, %d may be ignored", n, len(want), tt.ignored)
			}

			if !reflect.DeepEqual(got, Service(tt.srv)) {
				t.Errorf("Got  %+v\nwant %+v", got, tt.srv)
			}
		})
	}
}

// Every service that Unpack supports must have a round trip test.
func TestService_AllCovered(t *testing.T) {
	covered := make(map[ServiceID]bool)

	for _, tt := range serviceTests() {
		covered[tt.srv.Service()] = true
	}

	for _, tt := range packTests() {
		covered[tt.srv.Service()] = true
	}

	supported := 0

	for id := range 1 << 16 {
		var srv Service

		// Other services accept no empty payload, or have their own type.
		_, err := Unpack([]byte{6, 16, byte(id >> 8), byte(id), 0, 6}, &srv)
		if _, unknown := srv.(*UnknownService); err == nil && unknown {
			continue
		}

		supported++

		if !covered[ServiceID(id)] {
			t.Errorf("There is no round trip test for service %v", ServiceID(id))
		}
	}

	if supported != 30 {
		t.Errorf("Found %d supported services, want 30", supported)
	}
}

func TestRoutingBusy_PackLimitsWaitTime(t *testing.T) {
	for wait, want := range map[time.Duration][]byte{
		-time.Second:             {0, 0},
		1999 * time.Microsecond:  {0, 1},
		65535 * time.Millisecond: {0xff, 0xff},
		65536 * time.Millisecond: {0xff, 0xff},
		1000 * time.Hour:         {0xff, 0xff},
	} {
		if data := AllocAndPack(&RoutingBusy{WaitTime: wait}); !bytes.Equal(data[8:10], want) {
			t.Errorf("%v: got % x, want % x", wait, data[8:10], want)
		}
	}
}

// The specification requires 4 for a lost message. For a busy message, its figure has 6 and its
// example has 4, so both must be accepted.
func TestRouting_StructureLength(t *testing.T) {
	tests := []struct {
		name    string
		payload serviceUnpackable
		data    []byte
		ok      bool
	}{
		{"lost 4", &RoutingLost{}, []byte{4, 0, 0, 5}, true},
		{"lost 6", &RoutingLost{}, []byte{6, 0, 0, 5}, false},
		{"lost 0", &RoutingLost{}, []byte{0, 0, 0, 5}, false},
		{"busy 6", &RoutingBusy{}, []byte{6, 0, 0, 100, 0, 0}, true},
		{"busy 4", &RoutingBusy{}, []byte{4, 0, 0, 100, 0, 0}, true},
		{"busy 8", &RoutingBusy{}, []byte{8, 0, 0, 100, 0, 0}, false},
		{"busy 0", &RoutingBusy{}, []byte{0, 0, 0, 100, 0, 0}, false},
		{"busy, truncated", &RoutingBusy{}, []byte{6, 0, 0, 100, 0}, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := test.payload.Unpack(test.data); (err == nil) != test.ok {
				t.Errorf("Got error %v, want success: %t", err, test.ok)
			}
		})
	}
}

func TestErrCode_TunnellingV2(t *testing.T) {
	tests := map[ErrCode]string{
		0x28: "Not authorised to use the requested individual address",
		0x2d: "Requested individual address is not a tunnelling address",
		0x2e: "Requested individual address is already in use",
	}

	for code, want := range tests {
		if got := code.String(); got != want {
			t.Errorf("Got %q for %#x, want %q", got, uint8(code), want)
		}
	}
}

// Connections must not fail because of the response data block, as the tunnel works without it.
func TestConnRes_DataBlock(t *testing.T) {
	head := []byte{7, 0, 8, 1, 192, 0, 2, 1, 0x0e, 0x57}

	for _, block := range [][]byte{nil, {4}, {4, 4, 0x11}, {2, 3}, {4, 3, 0x11, 0xfa}, {0, 0, 0x11, 0xfa}} {
		// A reused structure must not keep the old address.
		res := ConnRes{IndividualAddr: 0x1101}
		if _, err := res.Unpack(slices.Concat(head, block)); err != nil {
			t.Errorf("Unexpected error for block % x: %v", block, err)
		}

		if res.Channel != 7 || res.Control.Port != 3671 || res.IndividualAddr != 0 {
			t.Errorf("Got %+v for block % x", res, block)
		}
	}
}

func TestConnReq_InvalidRequestInfo(t *testing.T) {
	head := bytes.Repeat([]byte{8, 1, 0, 0, 0, 0, 0, 0}, 2)

	for _, info := range [][]byte{{5, 4, 2, 0, 0x11}, {6, 4, 2, 0}, {6, 4, 2, 0, 0x11}, {6, 3, 2, 0, 0x11, 0xfa}} {
		if _, err := new(ConnReq).Unpack(slices.Concat(head, info)); err == nil {
			t.Errorf("No error for % x", info)
		}
	}
}
