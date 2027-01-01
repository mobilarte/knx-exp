// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"bytes"
	"container/list"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/internal/datasecure"
	"github.com/mobilarte/knx-exp/knx/knxnet"
)

const (
	testSecureTunnel = cemi.IndividualAddr(0x11ff)
	testSecureDevice = cemi.IndividualAddr(0x1101)
	testSecureGroup  = cemi.GroupAddr(1)
	testPlainGroup   = cemi.GroupAddr(2)
)

var testSecureKey = bytes.Repeat([]byte{0x42}, datasecure.KeySize)

func testDataSecureConfig() *DataSecureConfig {
	return &DataSecureConfig{
		Keys:    map[cemi.GroupAddr][]byte{testSecureGroup: testSecureKey},
		Senders: map[cemi.IndividualAddr]uint64{testSecureDevice: 100},
	}
}

func testDataSecure(t *testing.T, config *DataSecureConfig, address cemi.IndividualAddr) *dataSecure {
	t.Helper()

	ds, err := newDataSecure(config, address, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	return ds
}

func testGroupReq(group cemi.GroupAddr, command GroupCommand, data ...byte) *cemi.LDataReq {
	return &cemi.LDataReq{LData: buildGroupOutbound(GroupEvent{Command: command, Destination: group, Data: data})}
}

// secureIndication is a telegram from the test device with the given sequence number.
func secureIndication(t *testing.T, sequence uint64, data ...byte) *cemi.LDataInd {
	t.Helper()

	config := testDataSecureConfig()
	ds := testDataSecure(t, config, testSecureDevice)
	ds.next = sequence

	msg, err := ds.protect(testGroupReq(testSecureGroup, GroupWrite, data...))
	if err != nil {
		t.Fatal(err)
	}

	return &cemi.LDataInd{LData: msg.(*cemi.LDataReq).LData}
}

// repack sends the message through the encoding of a frame.
func repack(t *testing.T, msg cemi.Message) cemi.Message {
	t.Helper()

	buffer := make([]byte, cemi.Size(msg))
	cemi.Pack(buffer, msg)

	var unpacked cemi.Message
	if _, err := cemi.Unpack(buffer, &unpacked); err != nil {
		t.Fatal(err)
	}

	return unpacked
}

func TestDataSecure_RoundTrip(t *testing.T) {
	for size := range cemi.MaxDataLength - 13 + 1 {
		data := bytes.Repeat([]byte{0x2a}, size)
		ind := repack(t, secureIndication(t, 101, data...)).(*cemi.LDataInd)

		app := ind.Data.(*cemi.AppData)
		if want := 13 + max(size, 1); len(app.Data) != want || app.Command != cemi.Escape || app.Data[0] != 0x31 {
			t.Fatalf("%d bytes: got %d bytes, want %d", size, len(app.Data), want)
		}

		if standard := ind.Control1&cemi.Control1StdFrame != 0; standard != (size <= 2) {
			t.Errorf("%d bytes: standard frame is %v", size, standard)
		}

		plain, ok := testDataSecure(t, testDataSecureConfig(), testSecureTunnel).unprotect(ind).(*cemi.LDataInd)
		if !ok {
			t.Fatalf("%d bytes: telegram has been discarded", size)
		}

		want := &cemi.AppData{Command: cemi.GroupValueWrite, Data: data}
		if size == 0 {
			want.Data = []byte{0}
		}

		if !reflect.DeepEqual(plain.Data, want) || plain.Source != testSecureDevice {
			t.Errorf("%d bytes: got %v", size, plain.Data)
		}
	}
}

func TestDataSecure_Protect(t *testing.T) {
	ds := testDataSecure(t, testDataSecureConfig(), testSecureTunnel)
	first := ds.next

	plain := testGroupReq(testPlainGroup, GroupWrite, 1)
	if msg, err := ds.protect(plain); err != nil || msg != cemi.Message(plain) {
		t.Errorf("plain group address: got %v, %v", msg, err)
	}

	req := testGroupReq(testSecureGroup, GroupWrite, 1)
	req.Source = 0x1234

	msg, err := ds.protect(req)
	if err != nil {
		t.Fatal(err)
	}

	if secure := msg.(*cemi.LDataReq); secure.Source != testSecureTunnel {
		t.Errorf("got source %v", secure.Source)
	}

	if app := req.Data.(*cemi.AppData); app.Command != cemi.GroupValueWrite || req.Source != 0x1234 {
		t.Error("the original has been changed")
	}

	// Nothing may leave without encryption, and a failure must not use a number.
	for name, data := range map[string]cemi.TransportUnit{
		"too long": &cemi.AppData{Command: cemi.GroupValueWrite, Data: make([]byte, 243)},
		"command":  &cemi.AppData{Command: cemi.MemoryWrite, Data: []byte{1}},
		"numbered": &cemi.AppData{Command: cemi.GroupValueWrite, Numbered: true},
		"control":  &cemi.ControlData{},
	} {
		req := testGroupReq(testSecureGroup, GroupWrite)
		req.Data = data

		if msg, err := ds.protect(req); err == nil || msg != nil {
			t.Errorf("%s: got %v, %v", name, msg, err)
		}
	}

	if ds.next != first+1 {
		t.Errorf("used %d sequence numbers, want 1", ds.next-first)
	}

	ds.next = datasecure.MaxSequence
	if _, err := ds.protect(req); err != nil {
		t.Errorf("highest sequence number: %v", err)
	}

	if _, err := ds.protect(req); err == nil {
		t.Error("sequence numbers must not start again")
	}
}

func TestDataSecure_Rejected(t *testing.T) {
	plain := &cemi.LDataInd{LData: testGroupReq(testSecureGroup, GroupWrite, 1).LData}
	plain.Source = testSecureDevice

	// change returns a modified telegram with the sequence number 101.
	change := func(modify func(ind *cemi.LDataInd, data []byte)) *cemi.LDataInd {
		ind := secureIndication(t, 101, 1)
		modify(ind, ind.Data.(*cemi.AppData).Data)

		return ind
	}

	for name, test := range map[string]struct {
		ind  *cemi.LDataInd
		want error
	}{
		"plain":         {plain, ErrDataSecurePlain},
		"old number":    {secureIndication(t, 99, 1), ErrDataSecureSequence},
		"repetition":    {secureIndication(t, 100, 1), nil},
		"forged number": {change(func(_ *cemi.LDataInd, data []byte) { data[2] = 0xff }), ErrDataSecureInvalid},
		"forged value":  {change(func(_ *cemi.LDataInd, data []byte) { data[9] ^= 1 }), ErrDataSecureInvalid},
		"tool key":      {change(func(_ *cemi.LDataInd, data []byte) { data[1] |= 0x80 }), ErrDataSecureInvalid},
		"too short": {change(func(ind *cemi.LDataInd, data []byte) {
			ind.Data.(*cemi.AppData).Data = data[:5]
		}), ErrDataSecureInvalid},
		"unknown sender": {change(func(ind *cemi.LDataInd, _ []byte) { ind.Source++ }), ErrDataSecureSender},
		"other group": {change(func(ind *cemi.LDataInd, _ []byte) {
			ind.Destination = uint16(testPlainGroup)
		}), ErrDataSecureKey},
	} {
		var reasons []error

		config := testDataSecureConfig()
		config.SaveSequence = func(cemi.IndividualAddr, uint64) { t.Errorf("%s: sequence number has been saved", name) }
		config.Rejected = func(source cemi.IndividualAddr, destination cemi.GroupAddr, reason error) {
			if source != test.ind.Source || uint16(destination) != test.ind.Destination {
				t.Errorf("%s: got addresses %v and %v", name, source, destination)
			}

			reasons = append(reasons, reason)
		}
		ds := testDataSecure(t, config, testSecureTunnel)

		if msg := ds.unprotect(test.ind); msg != nil {
			t.Errorf("%s: got message %v", name, msg)
		}

		if test.want == nil && len(reasons) != 0 {
			t.Errorf("%s: got reasons %v", name, reasons)
		} else if test.want != nil && (len(reasons) != 1 || !errors.Is(reasons[0], test.want)) {
			t.Errorf("%s: got reasons %v, want %v", name, reasons, test.want)
		}

		// The sender must not be blocked afterwards.
		ds.config.SaveSequence = nil

		if ds.unprotect(secureIndication(t, 101, 1)) == nil {
			t.Errorf("%s: next telegram has been discarded", name)
		}
	}
}

// The content is verified, but useless. The number counts nevertheless.
// 5.2.1.4 Error - and exception handling
func TestDataSecure_InvalidContent(t *testing.T) {
	for _, content := range [][]byte{{0x04, 0x81}, {0x40, 0x81}, {0x00}, {}, {0x02, 0x81}} {
		ds := testDataSecure(t, testDataSecureConfig(), testSecureTunnel)
		ind := secureIndication(t, 101, 1)

		data, err := ds.ciphers[testSecureGroup].Seal(
			secureHeader(&ind.LData), datasecure.ControlEncrypted, 101, content)
		if err != nil {
			t.Fatal(err)
		}

		ind.Data = &cemi.AppData{Command: cemi.Escape, Data: append([]byte{secureCommand}, data...)}

		if msg := ds.unprotect(ind); msg != nil || ds.senders[testSecureDevice] != 101 {
			t.Errorf("content % x: got %v, last number %d", content, msg, ds.senders[testSecureDevice])
		}
	}
}

func TestDataSecure_AuthenticationOnly(t *testing.T) {
	ds := testDataSecure(t, testDataSecureConfig(), testSecureTunnel)
	ind := secureIndication(t, 101, 1)

	data, err := ds.ciphers[testSecureGroup].Seal(
		secureHeader(&ind.LData), datasecure.ControlAuthenticated, 101, []byte{0, 0x81})
	if err != nil {
		t.Fatal(err)
	}

	ind.Data = &cemi.AppData{Command: cemi.Escape, Data: append([]byte{secureCommand}, data...)}

	if ds.unprotect(ind) == nil {
		t.Error("telegram has been discarded")
	}
}

func TestDataSecure_Unaffected(t *testing.T) {
	individual := secureIndication(t, 101, 1)
	individual.Control2 &^= cemi.Control2GroupAddr

	broadcast := secureIndication(t, 101, 1)
	broadcast.Destination = 0

	messages := []cemi.Message{
		&cemi.LDataInd{LData: testGroupReq(testPlainGroup, GroupWrite, 1).LData},
		&cemi.LDataCon{LData: secureIndication(t, 101, 1).LData},
		&cemi.LBusmonInd{}, individual, broadcast,
	}

	for _, ds := range []*dataSecure{nil, testDataSecure(t, testDataSecureConfig(), testSecureTunnel)} {
		for _, msg := range messages {
			if got := ds.unprotect(msg); !reflect.DeepEqual(got, msg) {
				t.Errorf("got %v, want %v", got, msg)
			}
		}
	}
}

func TestNewDataSecure(t *testing.T) {
	now := sequenceEpoch.Add(time.Minute)
	early := sequenceEpoch.Add(-time.Hour)

	for _, test := range []struct {
		next, want uint64
		now        time.Time
	}{{0, 60000, now}, {100, 60000, now}, {70000, 70000, now}, {5, 5, early}, {0, 0, early}} {
		ds, err := newDataSecure(&DataSecureConfig{NextSequence: test.next}, testSecureTunnel, test.now)

		if test.want == 0 {
			if err == nil {
				t.Error("expected an error for a wrong clock")
			}
		} else if err != nil || ds.next != test.want {
			t.Errorf("NextSequence %d: got %v, %v", test.next, ds, err)
		}
	}

	if _, err := newDataSecure(&DataSecureConfig{
		Keys: map[cemi.GroupAddr][]byte{1: make([]byte, 15)},
	}, testSecureTunnel, now); err == nil {
		t.Error("expected an error for a short key")
	}

	// Routers can also be used for receiving only.
	ds, err := newDataSecure(testDataSecureConfig(), 0, now)
	if err != nil {
		t.Fatal(err)
	}

	if ds.unprotect(secureIndication(t, 101, 1)) == nil {
		t.Error("telegram has been discarded without an address")
	}

	if msg, err := ds.protect(testGroupReq(testSecureGroup, GroupWrite, 1)); err == nil || msg != nil {
		t.Errorf("sending without an address: got %v, %v", msg, err)
	}

	if _, err := NewTunnel("127.0.0.1:1", knxnet.TunnelLayerData,
		TunnelConfig{DataSecure: testDataSecureConfig()}); err == nil || !strings.Contains(err.Error(), "IndividualAddr") {
		t.Errorf("no address: got %v", err)
	}
}

func TestDataSecureConfig_Hidden(t *testing.T) {
	config := testDataSecureConfig()
	tunnel := TunnelConfig{DataSecure: config}

	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		for _, value := range []any{config, *config, tunnel} {
			if text := fmt.Sprintf(format, value); strings.Contains(text, "66 66") || strings.Contains(text, "0x42, ") ||
				strings.Contains(text, "BBBB") {
				t.Errorf("%s reveals the key: %s", format, text)
			}
		}
	}
}

// Parallel senders must not mix up the order of the sequence numbers, and a device answers.
func TestGroupTunnel_DataSecure(t *testing.T) {
	// The device knows the tunnel as sender.
	device := testDataSecure(t, &DataSecureConfig{
		Keys:    testDataSecureConfig().Keys,
		Senders: map[cemi.IndividualAddr]uint64{testSecureTunnel: 0},
		Rejected: func(_ cemi.IndividualAddr, _ cemi.GroupAddr, reason error) {
			t.Errorf("device has rejected a telegram: %v", reason)
		},
	}, testSecureDevice)

	gw := newTestGatewayUDP(t, func(req testRequest) bool {
		switch req.service {
		case knxnet.ConnReqService:
			data := testConnRes(req.link).(testRes)
			data.data[len(data.data)-2], data.data[len(data.data)-1] = byte(testSecureTunnel>>8), byte(testSecureTunnel&0xff)
			req.send(data)

			return true
		case knxnet.TunnelReqService:
			var msg cemi.Message
			if _, err := cemi.Unpack(req.frame[10:], &msg); err != nil {
				t.Error(err)
				return false
			}

			if device.unprotect(&cemi.LDataInd{LData: msg.(*cemi.LDataReq).LData}) == nil {
				return false
			}

			answer, err := device.protect(testGroupReq(testSecureGroup, GroupResponse, 7))
			if err != nil {
				t.Error(err)
				return false
			}

			req.send(&knxnet.TunnelReq{
				Channel: req.channel, SeqNumber: req.seqNumber,
				Payload: &cemi.LDataInd{LData: answer.(*cemi.LDataReq).LData},
			})
		}

		return false
	})

	tunnel, err := NewGroupTunnel(gw.address, TunnelConfig{
		IndividualAddr: testSecureTunnel, DataSecure: testDataSecureConfig(),
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(tunnel.Close)

	const count = 20

	var wg sync.WaitGroup

	for range count {
		wg.Go(func() {
			if err := tunnel.Send(GroupEvent{Command: GroupRead, Destination: testSecureGroup}); err != nil {
				t.Error(err)
			}
		})
	}

	wg.Wait()

	for i := range count {
		select {
		case event := <-tunnel.Inbound():
			want := GroupEvent{GroupResponse, testSecureDevice, testSecureGroup, []byte{7}}
			if !reflect.DeepEqual(event, want) {
				t.Errorf("got %v, want %v", event, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("got only %d responses", i)
		}
	}
}

func TestGroupRouter_DataSecure(t *testing.T) {
	client, gateway := newDummySockets()

	defer client.closeIn()
	defer gateway.closeIn()

	config := testDataSecureConfig()
	router := GroupRouter{
		Router: &Router{
			sock: client, config: RouterConfig{RetainCount: 3, ResendLost: true}, retainer: list.New(),
			inbound: make(chan cemi.Message, 1), done: make(chan struct{}),
			dataSecure: testDataSecure(t, config, testSecureTunnel),
		},
		inbound: make(chan GroupEvent, 1),
	}

	go router.serve()
	go serveGroupInbound(router.Router.Inbound(), router.inbound)

	device := testDataSecure(t, &DataSecureConfig{
		Keys: config.Keys, Senders: map[cemi.IndividualAddr]uint64{testSecureTunnel: 0},
	}, testSecureDevice)

	if err := router.Send(GroupEvent{Command: GroupWrite, Destination: testSecureGroup, Data: []byte{5}}); err != nil {
		t.Fatal(err)
	}

	// A message that is sent again needs a new sequence number, or else the devices ignore it.
	for range 2 {
		select {
		case msg := <-gateway.Inbound():
			ind, ok := device.unprotect(msg.(*knxnet.RoutingInd).Payload).(*cemi.LDataInd)
			if !ok || ind.Source != testSecureTunnel || !bytes.Equal(ind.Data.(*cemi.AppData).Data, []byte{5}) {
				t.Fatalf("device got %v", ind)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("device got no message")
		}

		router.resendLost(1)
	}

	if err := gateway.Send(&knxnet.RoutingInd{Payload: secureIndication(t, 101, 6)}); err != nil {
		t.Fatal(err)
	}

	select {
	case event := <-router.Inbound():
		if want := (GroupEvent{GroupWrite, testSecureDevice, testSecureGroup, []byte{6}}); !reflect.DeepEqual(event, want) {
			t.Errorf("got %v, want %v", event, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("got no event")
	}
}

func TestNewRouter_Secure(t *testing.T) {
	// The group and port are not used by KNX, so that real traffic cannot interfere.
	const address = "239.255.77.77:0"

	if _, err := NewRouter(address, RouterConfig{Secure: &knxnet.SecureRouterConfig{}}); err == nil {
		t.Error("expected an error without a key")
	}

	router, err := NewRouter(address, RouterConfig{Secure: &knxnet.SecureRouterConfig{
		BackboneKey: testSecureKey, Latency: 10 * time.Millisecond, InitialTime: 5000,
	}})
	if err != nil {
		t.Skipf("Multicast is not available: %v", err)
	}

	defer router.Close()

	if now := router.SecureTime(); now < 5000 || now > 65000 {
		t.Errorf("got time %d", now)
	}
}
