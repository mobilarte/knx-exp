// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/mobilarte/knx-exp/knx/knxnet"
)

func TestCollect(t *testing.T) {
	inbound := make(chan knxnet.Service, 3)
	inbound <- &knxnet.SearchRes{}
	inbound <- &knxnet.DiscRes{}
	inbound <- &knxnet.SearchRes{}

	results, err := collect[*knxnet.SearchRes](inbound, 50*time.Millisecond)
	if err != nil || len(results) != 2 {
		t.Errorf("Got %d results and error %v, want 2 results", len(results), err)
	}

	results, err = collect[*knxnet.SearchRes](inbound, time.Millisecond)
	if err != nil || results == nil || len(results) != 0 {
		t.Errorf("Got %v and error %v, want an empty slice", results, err)
	}
}

// If the socket fails, the functions must return at once.
func TestCollect_SocketClosed(t *testing.T) {
	inbound := make(chan knxnet.Service, 1)
	inbound <- &knxnet.SearchRes{}

	close(inbound)

	start := time.Now()

	results, err := collect[*knxnet.SearchRes](inbound, time.Minute)
	if !errors.Is(err, errInboundClosed) || len(results) != 1 {
		t.Errorf("Got %d results and error %v, want 1 result and %v", len(results), err, errInboundClosed)
	}

	if _, err := waitFor[*knxnet.DescriptionRes](inbound, time.Minute); !errors.Is(err, errInboundClosed) {
		t.Errorf("Got error %v, want %v", err, errInboundClosed)
	}

	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("Took %v", elapsed)
	}
}

func TestDescribeTunnel(t *testing.T) {
	server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = server.Close() }()

	// The server does not respond yet.
	res, err := DescribeTunnel(server.LocalAddr().String(), 50*time.Millisecond)
	if !errors.Is(err, ErrResponseTimeout) || res != nil {
		t.Errorf("Got %v and error %v, want error %v", res, err, ErrResponseTimeout)
	}

	// It only responds if the request does not contain our address, as it may be wrong behind NAT.
	go func() {
		buffer := make([]byte, 1024)

		for {
			n, client, err := server.ReadFromUDP(buffer)
			if err != nil {
				return
			}

			var srv knxnet.Service
			if _, err := knxnet.Unpack(buffer[:n], &srv); err != nil {
				continue
			}

			req, ok := srv.(*knxnet.DescriptionReq)
			if !ok || req.HostInfo != (knxnet.HostInfo{Protocol: knxnet.UDP4}) {
				continue
			}

			_, _ = server.WriteToUDP(knxnet.AllocAndPack(&knxnet.DescriptionRes{
				DeviceHardware: knxnet.DeviceInformationBlock{FriendlyName: "test"},
			}), client)
		}
	}()

	res, err = DescribeTunnel(server.LocalAddr().String(), 5*time.Second)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if res.DeviceHardware.FriendlyName != "test" {
		t.Errorf("Unexpected response: %+v", res)
	}
}

func TestDescribeTunnelExtended(t *testing.T) {
	server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = server.Close() }()

	// The server only responds if the request contains the expected parameter, and not our address,
	// as it may be wrong behind NAT.
	go func() {
		buffer := make([]byte, 1024)

		for {
			n, client, err := server.ReadFromUDP(buffer)
			if err != nil {
				return
			}

			var srv knxnet.Service
			if _, err := knxnet.Unpack(buffer[:n], &srv); err != nil {
				continue
			}

			req, ok := srv.(*knxnet.SearchReqExt)
			if !ok || len(req.Parameters) != 1 || req.HostInfo != (knxnet.HostInfo{Protocol: knxnet.UDP4}) {
				continue
			}

			_, _ = server.WriteToUDP(knxnet.AllocAndPack(&knxnet.SearchResExt{
				DescriptionB: knxnet.DescriptionBlock{ExtendedInfo: knxnet.ExtendedDeviceInfoDIB{
					Type: knxnet.DescriptionTypeExtendedDeviceInfo, MaxAPDULength: 240,
				}},
			}), client)
		}
	}()

	address := server.LocalAddr().String()

	res, err := DescribeTunnelExtended(address, 50*time.Millisecond)
	if !errors.Is(err, ErrResponseTimeout) || res != nil {
		t.Errorf("Got %v and error %v, want error %v", res, err, ErrResponseTimeout)
	}

	res, err = DescribeTunnelExtended(address, 5*time.Second,
		knxnet.RequestDIBs(knxnet.DescriptionTypeExtendedDeviceInfo))
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if res.DescriptionB.ExtendedInfo.MaxAPDULength != 240 {
		t.Errorf("Unexpected response: %+v", res)
	}

	if _, err := DescribeTunnelExtended(address, time.Minute, knxnet.SelectMACAddress(nil)); err == nil {
		t.Error("Expected an error for an invalid parameter")
	}
}
