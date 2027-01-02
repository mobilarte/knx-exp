# Changelog

Notable changes to `knx-exp`, newest first. Versions follow the Git tags.

## Unreleased

### Check before upgrading

`Unpack` no longer turns invalid data into values that look valid:

- **DPT 11.001:** a date with only zeros returns `ErrOutOfRange`. Before, it was read as 1990-01-01. `Pack` sends
  zeros for an invalid date, so 31 February also arrived as 1990-01-01.
- **DPT 5.006:** the value 255 returns `ErrInvalidData`. It is reserved, and the specification says to ignore it.
- **DPT 16.000:** characters that are not ASCII are read as a space, as in `Pack`. Before, the highest bit was cleared,
  so `Zürich` sent as ISO-8859-1 was read as `Z|rich`, and the byte 80h ended the text.
- **DPT 28.001:** text that is not valid UTF-8 returns `ErrInvalidData`. Before, it was returned unchanged. `Pack`
  replaces invalid bytes with a space.
- **Reserved bits are rejected by all types** with `ErrBadReservedBits`. Before, DPT 1.xxx, 3.xxx, 10.001, 11.001,
  19.001 and the fifth byte of 251.600 ignored them. A device that sets them by mistake now causes an error. If this
  happens with a correct device, check first whether the type is the right one.

### Added

- 32 datapoint types, which makes 250 in total:
  - Lighting: 249.600 (transition of brightness and colour temperature), 250.600, 252.600, 253.600 and 254.600
    (relative control of colour temperature, RGBW, xyY and RGB), 21.601 (errors of a light actuator).
  - Room control: 222.100, 222.101, 275.100 and 275.101 (setpoints for comfort, standby, economy and building
    protection). A setpoint that is not valid is `NaN`.
  - Scenes and outputs: 26.001 (scene information), 27.001 (state of up to 16 outputs).
  - Status: 6.020, 21.100 to 21.107, 21.1000, 21.1001, 21.1010, 22.100 to 22.103, 22.1000 and 22.1010. The comment of
    each type lists the meaning of the bits.
  - Characters: 4.001 (ASCII) and 4.002 (ISO 8859-1).
- `IsValid` for DPT 5.001, 5.003 and 9.xxx. `Pack` cannot return an error and sends the closest limit for values out of
  range, so use `IsValid` to check them before. The other types without `IsValid` can send every value.
- The comment of each datapoint type has a reference to the KNX Standard or the master data. The package comment of
  `knx/dpt` explains when `IsValid` is false and what `Unpack` rejects.

### Fixed

- DPT 21.001 and 21.002 send reserved bits as 0. Before, `Pack` sent them if they were set in the value.
- DPT 17.001, 18.001, 242.600 and 251.600 return `ErrBadReservedBits` if reserved bits are set. Before, they
  returned `ErrOutOfRange`, `ErrInvalidData` or `ErrInvalidLength`.

## v1.2.1 (2027-01-02)

### Fixed

- `DescribeTunnel` and `DescribeTunnelExtended` work behind NAT, for example in WSL or a container. They no longer
  send the local address, so the server responds to the address that the request came from. Tunnels already did this
  by default, see `TunnelConfig.SendLocalAddress`.

## v1.2.0 (2027-01-02)

Adds KNX Secure for tunnels and routing, keyrings from ETS, the extended search and the tunnelling features. Code
for v1.1.0 still compiles, but some values and texts have changed, see the next section.

KNX Secure is new and has not been reviewed by an independent security expert, see [SECURE.md](SECURE.md). It is
off by default.

### Check before upgrading

- **DPT 19.001 with the time 24:00:00 keeps its date.** `Unpack` sets `Date` to 00:00:00 of the
  received day, together with `SP24`. Before, `Date` was the next day. Add one day to get the point
  in time. `String()` now includes the date, and `Pack` sends it. To send only the time, leave `Date`
  empty or set `NY`, `ND` and `NDOW`. Before, `Pack` ignored `Date` if `SP24` was set.
- **The texts of DPT 1.1200 and 1.1201 were swapped.** For 1.1200, false is "Consumer" and true is
  "Producer". For 1.1201, false is "Positive" and true is "Negative". Only `String()` was wrong, the
  values and telegrams are unchanged. Remove any workaround, and check code that sets these values
  according to the old texts.

### Added

- DPT 2.003 to 2.012 (control types), 5.100 (fan stage), 9.031 (coefficient), 14.081 (reactive power)
  and 14.1201 (volume flux in l/s).
- `RoutingLost` and `RoutingBusy` can be packed, so they can now be sent with `RouterSocket.Send`.
- Extended search for servers with version 2 of the core services: `DiscoverExtended` and
  `DiscoverExtendedOnInterface` via multicast, `DescribeTunnelExtended` for a single server. Filters
  select servers by programming mode, MAC address or service. The response can also contain the security
  service, the tunnels with their addresses, the medium status and the maximum APDU length.
- `Tunnel.IndividualAddr` returns the individual address that the gateway has assigned to the tunnel.
- `TunnelConfig.IndividualAddr` requests a specific address. The gateway must support version 2 of the
  tunnelling service. If the gateway assigns another address, `NewTunnel` returns
  `ErrOtherIndividualAddr`.
- KNX IP Secure for tunnels: `TunnelConfig.Secure` encrypts the connection and verifies the gateway. It
  needs the user ID, the password of the tunnel and the device authentication code from ETS, and always
  uses TCP. `knxnet.DialTunnelSecure` provides the same for a socket. Wrong credentials lead to
  `knxnet.SessionAuthenticationFailed` or `knxnet.ErrDeviceAuthentication`.
- Package `knx/keyring` reads and decrypts the keyring (`.knxkeys`) of an ETS project. `Keyring.Tunnel` and
  `Interface.SecureConfig` provide the credentials for `TunnelConfig.Secure`.
- KNX IP Secure for routing: `RouterConfig.Secure` encrypts all packets with the backbone key, and keeps the
  common time of the multicast group synchronized. `Backbone.SecureConfig` of the keyring provides the
  settings. `Router.SecureTime` returns the time of the group. `knxnet.ListenRouterSecure` provides the same for a
  socket.
- KNX Data Secure: `DataSecure` in `TunnelConfig` and `RouterConfig` encrypts the telegrams to secure group addresses,
  and discards received ones that are not valid. `Keyring.DataSecureConfig` provides the keys and senders. To send
  them with a router, set `RouterConfig.IndividualAddr`. Use `SaveSequence` to store the sequence numbers, otherwise
  old telegrams can be repeated after a restart.
- Tunnelling features, for gateways with version 2 of the tunnelling service. `Tunnel.GetFeature` and
  `Tunnel.SetFeature` read and write them, for example the state of the bus connection or the maximum
  APDU length. `Tunnel.FeatureInfo` delivers changes that the gateway reports. Older gateways lead to
  `ErrFeaturesNotSupported`.
- Error codes `ErrAuthorisation` (28h), `ErrNoTunnellingAddress` (2Dh) and `ErrConnectionInUse` (2Eh).

### Fixed

- A tunnel no longer ends if the gateway has no contact to the KNX bus while reconnecting (error 27h). It
  tries again until `ReconnectTimeout`.
- `RoutingLost` and `RoutingBusy` with a wrong structure length are rejected.
- DPT 14.072 used macrons instead of minus signs in its unit. It is now `W m⁻¹ K⁻¹`,
  in both `Unit()` and `String()`. Adjust code that compares the old text.
- DPT 13.1201 printed two spaces before the unit.
- DPT 14.024 has the unit `C` instead of `c`, in both `Unit()` and `String()`.
- DPT 20.105 displays code 2 as "Morning Warmup" instead of "Morning Pump". The constant is now
  `HVACContrMode_Morning_Warmup`, the old name is deprecated.
- A malformed IP configuration or KNX address block no longer makes the whole description or
  diagnostic response unusable. The block is skipped and logged.

## v1.1.0 (2026-12-29)

Upgrading from v1.0.0 is recommended: malformed packets could crash or block a
program using it. Some changes can break existing code, see the next section.

### Check before upgrading

- **Go 1.27.0 is required** (before: 1.26). Older versions are not supported.
- **Slow readers now lose messages.** Tunnels and routers queue up to 64 incoming
  messages, and group clients another 64 events. When a queue is full, new
  messages are dropped and logged, see `util.SetLogger`. Before, nothing was
  dropped, but goroutines piled up without limit and the order was not guaranteed.
  Read from `Inbound()` continuously.
- **Routers no longer resend messages after `RoutingLost`.** The indication does not
  tell whose messages were lost, so commands that did arrive could be repeated. Set
  `RouterConfig.ResendLost` to get the old behaviour. `RetainCount` has no effect
  without it.
- **`RouterConfig.PostSendPauseDuration` 0 now means the default of 20 ms**, so that a
  zero `RouterConfig` works as documented. It disabled the pause before. Use a negative
  value for that, but note that the KNX specification expects at least 5 ms between
  messages after a router was busy.
- **`Router.Send` can block longer.** It waits as long as a busy router asks for, see
  below. If the router is closed meanwhile, `Send` returns an error.
- **`DescribeTunnel` returns `ErrResponseTimeout`** if the server does not answer in
  time. It returned `nil, nil` before.
- **Connecting to a closed UDP port takes until the response timeout.** On Linux, it could
  fail at once before.
- **The timing of tunnels follows the KNX specifications** 03_08_02 and 03_08_04. This
  changes `DefaultTunnelConfig` and the meaning of `TunnelConfig.ResendInterval`:
  - A message that is not confirmed within `ResendInterval` (now 1 s, before 500 ms) is
    repeated once. If this fails too, `Send` returns an error after 2 s and the tunnel
    reconnects. Before, it was repeated for 10 s. If you set a short `ResendInterval`, check
    that your gateway can answer within twice that time.
  - `HeartbeatInterval` is 60 s instead of 10 s, and the tunnel reconnects after four failed
    checks in a row instead of one. If a gateway fails without closing the connection, this
    can take over 100 s to notice, unless a message is sent.
  - Connection requests are no longer repeated, unless the gateway is busy.
- **Tunnels reconnect in more cases and for longer.** They now also do so if a message is not
  confirmed, or if the socket fails, such as a dropped TCP connection. They give up and close
  `Inbound()` after the new `TunnelConfig.ReconnectTimeout`, 120 s by default. Before, this
  happened after `ResponseTimeout`, 10 s by default.
- **`Tunnel.Send` returns the new `ErrConnectionLost`** at once if the connection ends
  before the gateway has confirmed the message. The message is not repeated, as it may have
  arrived. While the tunnel is reconnecting, `Send` waits for the new connection, up to
  `ResponseTimeout`.
- **`NewTunnel` limits the whole connection setup to `ResponseTimeout`.** Resolving the
  address and connecting through TCP could take longer before.
- **DPT 7.003 and 7.004 are packed differently.** The value is in milliseconds, as
  `Unit()` and `Unpack` already assumed. `DPT_7003(10).Pack()` now sends 1 instead
  of 1000. `IsValid()` accepts up to 655350 ms and 6553500 ms.
- **DPT 7.003 and 7.004 are rounded and limited to their range.** 19 ms is sent as 20 ms
  instead of 10 ms. Values out of range were sent as arbitrary numbers.
- **DPT 17.001 is displayed as 1 to 64**, like 18.001. The value itself is still 0 to 63.
  `Unpack` returns `ErrOutOfRange` for higher values instead of changing them to 63.
- **DPT 3.007 and 3.008 have new texts.** Step code 0 is "Break", and 3.008 uses "Up by" and
  "Down by" instead of "Decrease by" and "Increase by".
- **DPT 19.001 is stricter.** `Unpack` returns `ErrOutOfRange` for an invalid date or time, unless
  the fault flag is set. Parts that are marked as not valid are replaced by those of
  0000-01-01 00:00:00, and `String()` leaves them out.
- **DPT 24.001 and 28.001 are limited to 253 bytes.** Longer texts are cut. Before, the end of the
  frame including the terminating zero was lost.
- **`Send` returns an error** for an unknown `GroupEvent.Command`, for more than 255 bytes of
  data, and for messages without data. Before, the message was changed or the program crashed.
- **DPT 8.003 and 8.004 are now in milliseconds**, as `Unit()` already said. They
  were converted as if the value were in seconds. `DPT_8003(10).Pack()` now sends 1
  instead of 1000. If your code uses seconds, multiply by 1000. `String()` no longer
  prints decimals.
- **DPT 5.001, 5.003, 8.010 and 9.x are rounded** to the nearest value instead of being
  truncated. Sent values can differ from v1.0.0 by one step. For example, 50 % is
  sent as 128 instead of 127.
- **DPT 9.001 and 9.027 stay within their range.** The lowest values sent are
  -272.96 °C and -459.52 °F, instead of -273.12 and -459.84. Received values further
  below the minimum return `ErrOutOfRange` instead of being raised to it.
- **DPT 8.010 treats `0x7FFF` as invalid data.** `Unpack` returns `ErrInvalidData`,
  and the largest value is 327.66 %.
- **DPT 24.001 and 28.001 require the terminating zero byte.** `Unpack` returns
  `ErrInvalidData` if it is missing. Before, the last character was lost.
- **`DPT_9004.Unit()` returns "lx"** instead of "lux", the same as `String()`.
- **`DPT_5003.String()` rounds** to whole degrees instead of truncating.
- **`dpt.Produce("8.011")` returns a `DPT_8011`.** It returned a `DPT_8010`.
- **`DiagnosticRes` has no `HostInfo` any more.** Diagnostic responses do not contain
  one, and it was never filled in.
- **`NewBasicConfigReq` no longer sets the gateway** to 192.168.1.2. Set `IPConfig`
  yourself. It is only sent if at least one field is set.
- **Packets with a wrong length are rejected.** `knxnet.Unpack` returns the new
  `ErrPacketLength` if the length in the header does not match the data.
- **`util.Logger` is replaced by `util.SetLogger`.** The variable could not be changed safely while
  a connection was open. Write `util.SetLogger(logger)` instead of `util.Logger = logger`.

### Fixed: malformed packets

- A manufacturer data block (DIB) of 3 bytes crashed the program. Longer blocks
  lost their last two bytes.
- DIBs with a length below 2 or beyond the end of the packet could crash the
  program or cause an endless loop. They now return an error.
- A TCP header with a total length below 6 caused an endless loop or lost the
  start of the next frame. The connection is now closed.
- Truncated cEMI additional info, device descriptions, and DPT 24.001 and 28.001
  values return an error instead of causing a panic.
- cEMI application data that is shorter than its length field, or has length 0, is
  rejected.

### Fixed: connections

- `Tunnel.Close` returns at once during a reconnect. It could block for `ResponseTimeout`,
  10 s by default.
- Tunnels work with gateways that use a separate port for data. The port in the connect
  response was ignored.
- If a gateway rejects a message, it is repeated once. The error text is readable and
  contains the `knxnet.ErrCode`.
- A pending `Tunnel.Send` no longer delays a reconnect.
- After a send timeout, the next message could be discarded by the gateway although `Send`
  reported success, because it had the same sequence number.
- A dropped TCP connection ended the tunnel for good.
- Heartbeats no longer overlap if the gateway answers slowly.
- Tunnels release their channel on the gateway before they reconnect, and close their
  socket when they give up.
- On Windows, a single UDP packet over 1024 bytes stopped a router or tunnel from
  receiving.
- On Linux, an ICMP "port unreachable" message, for example while a gateway restarts,
  stopped a tunnel from receiving.
- Closing a socket with unread messages left a goroutine behind.
- `Discover`, `DescribeTunnel` and the diagnostic functions return an error at once if
  the socket fails. They used full CPU power until the timeout. `Discover` and the
  diagnostic functions also return the responses received so far.
- Errors while closing sockets no longer end the whole program through
  `log.Fatal`. `Discover`, `DescribeTunnel` and the diagnostic functions return
  them, the others log them.
- `RoutingBusy` is handled as specified in 03_08_05. Sending stops at once for the
  requested time (up to 100 ms instead of 50 ms), plus a random time that grows with the
  number of recent busy frames. Overlapping requests no longer add up, and messages are
  still received during the wait.
- Routers send on the configured `Interface`. Before, it was only used for
  receiving.
- The socket is closed if joining the multicast group fails.

### Fixed: values and frames

- Tiny negative DPT 9.x values, such as the result of `0.3-0.1-0.2`, were sent as
  -20.48. They are now sent as 0.
- DPT 19.001 without a date was unpacked as 1899-11-30.
- DPT 19.001 with `SP24` was sent with a date of zeros that was marked as valid.
- `IsValid()` of DPT 16.001 and 24.001 rejected valid texts with umlauts, because it counted bytes.
- `Unit()` of DPT 8.012 and `IsValid()` of DPT 3.007 and 3.008 can be used with values, not only
  with pointers.
- `dpt.ListSupportedTypes` returns a sorted list.
- NaN is sent as `0x7FFF` ("invalid data") for DPT 8.010 and 9.x.
- DPT 9.x accepts `0xFFFF`, which is -327.68 and not invalid data.
- DPT 9.009 (air flow) supports negative values. They were sent as 0 and rejected
  when received.
- Diagnostic requests ask devices to reply to the multicast address. They contained
  the unusable address `0.0.0.0`, at least on Windows.
- Diagnostic responses are parsed correctly. The leading selector was read as a data
  block, which caused errors or invented service families. The layout follows the
  KNX specification 03_08_07 but has not been tested with a real device.
- `SearchRes`, `DescriptionRes`, `DiagnosticRes` and `BasicConfigurationReq` can be
  packed. `Pack` always panicked. All data blocks are now included.
- The device information block is packed correctly without a hardware address. The
  name was shifted by 6 bytes.
- `ControlField2.Hops()` returned the wrong bits.
- `LRawInd.MessageCode()` returned the code of L_Raw.con.
- `AppData.Pack` clears the header bytes, so reused buffers no longer leak old bits
  into the frame.
- `util.PackString` panicked if the text did not fit. It now truncates the text,
  always ends it with a zero byte, and returns an error if the buffer is too small.

### Added

- `DPT_19001.DayOfWeek` contains the received day. `DPT_19001.Holiday` marks a day from Monday to
  Friday that is not a working day. If you create the struct without field names, add them.
- The interface `dpt.Validator`, and `IsValid()` for DPT 19.001 and 28.001.
- `cemi.MaxDataLength`.
- `TunnelConfig.ReconnectTimeout`, see above. A negative value disables the limit.
- `TunnelSocket.SendTo` and `TunnelSocket.RemoteAddr`.
- `ErrResponseTimeout` and `ErrConnectionLost` are exported.
- `DiagnosticReq` and `BasicConfigurationReq` can be unpacked.
- Tests for malformed packets, TCP framing, closing sockets, bursts of group events, and rounding, and
  the fuzz test `FuzzUnpack` for the packet parser.

### Changed

- `knxnet` no longer prints to standard output.
- Updated `golang.org/x/net` to 0.65.0, `golang.org/x/text` to 0.45.0 and
  `golang.org/x/sys` to 0.51.0.
- The checks on GitHub include `govulncheck`.
- Updated the GitHub actions and pinned `golangci-lint` to 2.14.0.

## v1.0.0 (2026-03-12)

First tagged version. It covers all changes since the import from
[knx-go](https://github.com/vapourismo/knx-go) on 2022-07-05. Some of them were
also contributed back to `knx-go`.

### Differences from knx-go that can break code

- Individual and group addresses are checked when parsed from a string. Values out
  of range and the address zero return an error.
- `NewGroupAddr2` takes a `uint16` as second argument, so that the full sub group
  range 0 to 2047 can be used.
- DPT value ranges follow
  [Datapoint Types v02.02.01](https://support.knx.org/hc/en/article_attachments/15392631105682).
- Only the latest stable Go version is supported.

### Added

- `DescribeTunnel` requests the description of a single KNXnet/IP server. The
  parser accepts information blocks in any order and skips unknown ones.
- Diagnostic requests by MAC address or programming mode. Unfinished, as no device
  that answers them was available for testing.
- Tunnelling over TCP (`TunnelConfig.UseTCP`), taken from `knx-go`.
- `RouterConfig.MulticastLoopbackEnabled`. A program only sees the messages of
  other programs on the same machine if this is enabled in the listening program.
- `RouterConfig.PostSendPauseDuration`, a pause after sending that avoids flooding a
  KNXnet/IP server.
- A random additional wait time when a router reports that it is busy.
- The `dpt.Datapoint` interface, which combines a value with its unit and text.
- 48 datapoint types:
  - 2.001, 2.002, 3.007, 3.008
  - 5.005, 5.006, 5.010, 6.001, 6.010, 7.600
  - 8.001 to 8.007, 8.010, 8.011, 8.012
  - 9.009, 9.029, 9.030
  - 1.1200, 1.1201, 12.100, 12.101, 12.102, 12.1200, 12.1201, 13.1200, 13.1201
  - 14.080, 14.1200
  - 19.001, 20.002, 20.003, 20.014, 20.102, 20.105, 21.001, 21.002
  - 24.001, 29.010, 29.011, 29.012, 232.600, 242.600

### Changed

- `Discover` returns the same description types as `DescribeTunnel`.
- Datapoint conversion uses generics, and the type registry was simplified.
- The datapoint tests were rewritten.
- The `testify` dependency was removed. Only `golang.org/x` packages remain.
- Checks run on Linux, macOS and Windows, with `golangci-lint`.

### Fixed

- Data races in the tunnel client.
