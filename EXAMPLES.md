# Examples

This document is taken and adapted from [knx-go](https://github.com/vapourismo/knx-go).

## KNXnet/IP Group Client

If you simply want to send and receive group communication, the
[GroupTunnel](https://godoc.org/github.com/mobilarte/knx-exp/knx#GroupTunnel) or
[GroupRouter](https://godoc.org/github.com/mobilarte/knx-exp/knx#GroupRouter)
might be sufficient to you.

```go
package main

import (
	"log"
	"os"

	"github.com/mobilarte/knx-exp/knx"
	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/dpt"
	"github.com/mobilarte/knx-exp/knx/util"
)

func main() {
	// Setup logger for auxiliary logging. This enables us to see log messages from internal
	// routines.
	logger := log.New(os.Stdout, "", log.LstdFlags)
	util.SetLogger(logger)

	// Connect to the gateway.
	client, err := knx.NewGroupTunnel("10.0.0.7:3671", knx.DefaultTunnelConfig)
	if err != nil {
		log.Fatal(err)
	}

	// Close upon exiting. Even if the gateway closes the connection, we still have to clean up.
	defer client.Close()

	// Send 20.5°C to group 1/2/3.
	err = client.Send(knx.GroupEvent{
		Command:     knx.GroupWrite,
		Destination: cemi.NewGroupAddr3(1, 2, 3),
		Data:        dpt.DPT_9001(20.5).Pack(),
	})
	if err != nil {
		log.Fatal(err)
	}

	// Receive messages from the gateway. The inbound channel is closed with the connection.
	for msg := range client.Inbound() {
		var temp dpt.DPT_9001

		err := temp.Unpack(msg.Data)
		if err != nil {
			continue
		}

		logger.Printf("%+v: %v", msg, temp)
	}
}
```

In case you want to access a KNXnet/IP router instead of a gateway, simply replace

```go
client, err := knx.NewGroupTunnel("10.0.0.7:3671", knx.DefaultTunnelConfig)
```

with

```go
client, err := knx.NewGroupRouter("224.0.23.12:3671", knx.DefaultRouterConfig)
```

## KNXnet/IP CEMI Client

Use [Tunnel](https://godoc.org/github.com/mobilarte/knx-exp/knx#Tunnel) or
[Router](https://godoc.org/github.com/mobilarte/knx-exp/knx#Router) for finer control over the
communication with a gateway or router.

## KNX Bridge

Caveat: not yet include in `knx-exp`.

The **knxbridge** tool (in package `cmd/knxbridge`) has multiple use cases.

Expose a KNX network behind a gateway at `10.0.0.2:3671` on the multicast group `224.0.23.12:3671`.
This allows routers and router clients to access the network.

	$ knxbridge 10.0.0.2:3671 224.0.23.12:3671

Connect two KNX networks through gateways. In this example one gateway is at `10.0.0.2:3671`, the
other is at `10.0.0.3:3671`.

	$ knxbridge 10.0.0.2:3671 10.0.0.3:3671

## Discover all KNXnet/IP Servers

The following example shows how to discover all routers/gateways on a network.

```go
package main

import (
	"log"
	"os"
	"time"

	"github.com/kr/pretty"

	"github.com/mobilarte/knx-exp/knx"
	"github.com/mobilarte/knx-exp/knx/util"
)

func main() {
	// Setup logger for auxiliary logging. This enables us to 
    // see log messages from internal routines.
	logger := log.New(os.Stdout, "", log.LstdFlags)
	util.SetLogger(logger)

	servers, err := knx.Discover("224.0.23.12:3671", time.Millisecond*750)
	if err != nil {
		log.Fatal(err)
	}

	logger.Printf("%# v", pretty.Formatter(servers))
}
```

## Describe a Single KNXnet/IP Server

The following example shows how to get a description from a single server.

```go
package main

import (
	"log"
	"os"
	"time"

	"github.com/kr/pretty"

	"github.com/mobilarte/knx-exp/knx"
	"github.com/mobilarte/knx-exp/knx/util"
)

func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags)
	util.SetLogger(logger)

	// Describe KNXnet/IP server at given address and default port
	servers, err := knx.DescribeTunnel("192.168.1.254:3671", time.Millisecond*750)
	if err != nil {
		log.Fatal(err)
	}

	logger.Printf("%# v", pretty.Formatter(servers))
}
```
