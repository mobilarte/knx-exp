# TODO

Remarks from a project review on 2026-12-28 (commit `07c0a03` plus the
uncommitted `go.mod`/`go.sum` update).

Baseline: build, `go vet`, `gofmt`, `golangci-lint` and all tests (also with
`-race`) pass. None of the bugs below is caught by the existing tests.

**[confirmed]** = reproduced with a throwaway test. **[by reading]** = derived
from the code only; reproduce before fixing.

## 1. Critical: can be triggered from the network

Fixed on 2026-12-28, with regression tests in `knx/knxnet/dib_test.go` and
`socket_test.go`. The text below describes the state before the fix.

- [x] **A 3-byte manufacturer DIB crashes the process** [confirmed].
  `knx/knxnet/dib.go:476` slices `data[n+2 : n+uint(length)-2]`. With
  `length == 3` this panics (`slice bounds out of range [2:1]`) in the receive
  goroutine, where callers cannot recover it. The end should be
  `n+uint(length)`. With other lengths the last two data bytes are lost.
  A router socket decodes every service type, so one UDP packet to port 3671
  is enough.
- [x] **A TCP header with total length 0 causes an endless busy loop**
  [confirmed, about 400,000 iterations in 300 ms]. `knx/knxnet/socket.go:272`
  reads zero bytes, never consumes the header and peeks at it again. Lengths
  1 to 5 lose framing. Treat `totalLen < 6` as an error and close.

## 2. High: wrong behaviour in normal use

- [x] **`GroupRouter` drops events** [confirmed: 1 of 20 delivered in a burst].
  `knx/router.go:239` creates `inbound` unbuffered, while `serveGroupInbound`
  drops whatever cannot be delivered immediately. Use `inboundBufferSize`, as
  `NewGroupTunnel` does (20 of 20 delivered). Fixed on 2026-12-28.
- [x] **Tiny negative values are sent as -20.48** [confirmed], for all DPT 9.x
  types that allow negative values. `packF16` (`knx/dpt/formats.go:247`) adds
  2048 to the mantissa; for `-2.8e-17` (the result of `0.3-0.1-0.2`) the sum
  rounds to 2048, leaving only the sign bit. Round to an integer first, then
  encode the sign. Fixed on 2026-12-28.
- [x] **DPT 9.x truncates instead of rounding** [confirmed]. 0.29 °C became
  0.28 °C, and 216 of the 4096 values from -20.48 to 20.47 changed in a round
  trip. Fixed on 2026-12-28.
- [x] **DPT 5.001 and 5.003 truncate instead of rounding** [confirmed]. 26 of 256
  raw bytes changed in a round trip for 5.001 and 2 of 256 for 5.003.
  `DPT_5003.String()` truncated as well. Fixed on 2026-12-28.
- [x] **DPT 8.003 and 8.004 use the wrong scale** [confirmed]. They convert as
  if the value were in seconds, but `Unit()` and `String()` say "ms". 10 ms is
  packed as 1000 instead of 1. DPT 7.003 and 7.004 do it correctly. This changes
  the meaning of existing values, so note it in the changelog. The specification
  agrees: unit ms, resolution 10 ms and 100 ms (p. 37). Fixed on 2026-12-28.
- [x] **`DiagnosticRes.Unpack` does not skip the leading fields** [confirmed].
  `knx/knxnet/diagnostic.go` parses the whole body as DIBs, although the struct
  has `HostInfo` and `Selector` first. A leading selector gives either
  `unexpected EOF` or invented service families. Fixed on 2026-12-28: a response is
  a selector followed by DIBs, without `HostInfo`, as in Wireshark's dissector.
- [x] Confirm the diagnostic layout with 03_08_07. Figures 1 to 3 match, and the example
  frames of clause 5 are used as tests.
- [x] **Four `Pack` methods always panic** [confirmed]: `SearchRes`,
  `DescriptionRes`, `DiagnosticRes`, `BasicConfigurationReq`. They pass values
  to `util.PackSome`, but `Pack` has a pointer receiver. `Size()` and `Pack()` of
  the last two also omitted the DIBs and `IPConfig`. Fixed on 2026-12-28.

### Deviations from the KNX specification

Checked on 2026-12-28 against 03_07_02 Datapoint Types v02.02.01. The fixes to
5.001, 5.003, 7.003, 7.004, 8.011 and the 9.x encoding conform to it. The
points below did not. All were [confirmed] and fixed on 2026-12-28.

- [x] **9.x: valid data `0xFFFF` is rejected.** Only `0x7FFF` means invalid data
  (p. 39). `0xFFFF` is -327.68. Fix the mask in `unpackF16`.
- [x] **9.009 does not allow negative values.** The range is -671088.64 to
  670433.28 m³/h (p. 39). `Pack` sends -10 as 0, `Unpack` returns `ErrOutOfRange`.
- [x] **9.001 and 9.027 send a value below their minimum.** -273 °C is sent as
  -273.12 and -459.6 °F as -459.84, outside the ranges on p. 39 and 40. The closest
  values inside are -272.96 and -459.52. A strict receiver may reject the current
  ones. `Unpack` also turns any lower value into the minimum, without an error.
- [x] **8.010 truncates and ignores "invalid data".** 0.29 % is sent as 0.28 %, and
  4584 of 65535 raw values change in a round trip. `0x7FFF` shall mean invalid data
  (p. 37), but `Unpack` returns 327.67 and `Pack` can send it.
- [x] **24.001 and 28.001 do not check the terminating zero byte** (p. 60, 65).
  `Unpack` always removes the last byte, so "ab" without a terminator becomes "a".

## 3. Medium: connection handling

Tunnel (`knx/tunnel.go`)

Fixed on 2026-12-28, see `tunnel_reconnect_test.go`.

- [x] **`Close()` blocked during a reconnect** [confirmed: 4 s with a 4 s timeout; 10 s
  by default]. It now aborts the reconnect.
- [x] **A pending `Send` delayed a reconnect** [confirmed]. It now ends at once with
  `ErrConnectionLost`.
- [x] **A send timeout left the sequence number in doubt** [by reading]. If the gateway
  got the request but its ack was lost, the next telegram reused the number and could be
  discarded as a duplicate while `Send` reported success. The tunnel now reconnects.
- [x] **No reconnect if the socket closed** [confirmed with TCP]. The tunnel now opens a
  new socket for every reconnect.
- [x] **Heartbeats could overlap** [confirmed]. There is now one heartbeat worker per
  connection, which ends with it.

Differences from 03_08_04 Tunnelling v01.05.03 and 03_08_02 Core v01.05.01. Fixed on
2026-12-28, not tested with a real gateway yet.

- [x] **One failed heartbeat ended the connection.** The request is now repeated three times,
  both after a timeout and after an error status (Core p. 14).
- [x] **Heartbeats were sent every 10 s instead of 60 s** (Core p. 14).
- [x] **Unconfirmed requests were repeated every 500 ms for 10 s.** They are now repeated once
  after 1 s, and the tunnel reconnects after another second (Tunnelling p. 8).
- [x] **A `TUNNELLING_ACK` with an error status was not repeated.** It is now handled like a
  missing one (Tunnelling p. 8).
- [x] **Connection requests were repeated every 500 ms**, so a slow gateway could reserve
  several channels. They are now only repeated if the gateway is busy (Core p. 12).
- [x] **The data endpoint of the server was ignored** (Core p. 12, 31, 39). It is now used,
  unless its IP address differs from the gateway address, which indicates NAT.
- [x] The tunnel gave up if reconnecting took longer than 10 s. The limit is now 120 s and can
  be changed or disabled with `TunnelConfig.ReconnectTimeout`.

Router (`knx/router.go`)

- [x] **Resent messages were stored again** [confirmed: 4 sent, 4 resent, 8
  retained]. Duplicates displaced real history and were resent on the next
  `RoutingLost`. Fixed on 2026-12-28.
- [x] **Flow control did not follow the specification** (03_08_05 Routing v01.05.01,
  p. 10 and 11) [confirmed]. The wait was capped at 50 ms, the random time was mostly
  cut off, overlapping busy frames added up, receiving stopped, and waiting messages
  were still sent. Rewritten on 2026-12-28 in `knx/flow.go`.
- [x] **Resending after `RoutingLost` is now optional** (`RouterConfig.ResendLost`) and
  off by default. The specification does not mention it, and it can repeat relative
  commands.
- [x] Simplify the nested loop in `getLastMessages`.
- [ ] The retainer keeps the caller's message by reference (existing TODO in
  `send`). Later changes by the caller alter what is resent.
- [x] A zero `RouterConfig` left `PostSendPauseDuration` at 0, although the `NewRouter`
  comment promises defaults. 0 now means 20 ms, a negative value disables the pause.

Sockets and discovery

- [x] **Receive goroutine leaks after `Close()`** [confirmed]. It blocked on
  `inbound <- payload` when nobody read, for example when a late answer arrived after
  `Discover` had stopped reading. `Close()` now ends it. Fixed on 2026-12-28.
- [x] **Busy loop if the socket fails** [by reading]. `Discover`, `Diagnostic*` and
  `DescribeTunnel` did not check whether `Inbound()` is closed and spun until the
  timeout. They now return an error at once. Fixed on 2026-12-28.
- [x] **`DescribeTunnel` returned `nil, nil` on timeout**, inviting a nil
  dereference. It now returns `ErrResponseTimeout`. Fixed on 2026-12-28.
- [x] **Diagnostic requests advertised `0.0.0.0:3671`** as the reply address
  [confirmed on Windows]. They now contain the multicast address, like `Discover` and
  the example in 03_08_07 (p. 11). Fixed on 2026-12-28.
- [x] **ICMP "port unreachable" ended the UDP receiver** [confirmed on Linux, not on
  Windows]. The receiver now continues after such errors. Fixed on 2026-12-28.
- [x] **A UDP packet over 1024 bytes ended the receiver on Windows** [confirmed]. One
  such packet was enough to stop a router or tunnel. The buffer now fits any UDP
  packet. Fixed on 2026-12-28.

## 4. Low: datapoint types and API

Fixed on 2026-12-28, see `types_values_test.go` and `groups_check_test.go`.

- [x] DPT 24.001 and 28.001 documented truncation to 254 characters but did not truncate
  [confirmed: 300 characters gave 302 bytes]. The limit is now 253 bytes, because the
  first byte and the terminating zero also count. 28.001 is not cut inside a character.
- [x] `IsValid()` of 16.001 and 24.001 counted UTF-8 bytes, not characters. 14 umlauts were
  reported as invalid for 16.001 [confirmed].
- [x] DPT 19.001: `Unpack` without a date gave 1899-11-30 [confirmed], the received weekday was
  discarded, and a public holiday could not be sent. There are now the fields `DayOfWeek`
  and `Holiday`.
- [x] Invalid input was handled inconsistently. Rule: `Unpack` returns `ErrOutOfRange`, also for
  17.001, but accepts reserved codes of enumerations. `Pack` cannot return an error, so
  `IsValid()` is documented as the check.
- [x] 17.001 displayed scenes as 0-63, 18.001 as 1-64 (recommended on p. 49). Both use 1-64.
- [x] 3.007 and 3.008: step code 0 is displayed as "Break", and 3.008 as "Up" or "Down" (p. 30).
- [x] 9.004: `Unit()` returned "lux", `String()` prints "lx". Both are "lx" now.
- [x] `DPT_8012.Unit` and `IsValid` of 3.007/3.008 had pointer receivers, so they were missing
  from the value's method set.
- [x] There is now an optional interface `Validator` for `IsValid()`.
- [x] `ListSupportedTypes()` returned a random order.
- [x] `Send` returns an error for an unknown `GroupEvent.Command` and for data over 255 bytes.
- [x] A message with `Data == nil` caused a panic. `Send` now returns an error.
- [x] 7.003 and 7.004 truncated to their resolution, and values out of range were not limited.
- [x] Check the maximum data length against 03_06_03 EMI/IMI v01.03.03. It is 255 bytes
  (p. 75), including the first byte that is shared with the APCI.

## 5. Cleanup

- [x] Remove `fmt.Println` from `knx/knxnet/dib.go`.
  A library should not write to stdout.
- [x] `NewBasicConfigReq` hard-coded the gateway `192.168.1.2`. Removed.
- [ ] `BasicConfResetService` (REMOTE_RESET_REQUEST) is defined but not implemented:
  selector, command (1 = restart, 2 = factory reset), reserved byte (03_08_07, p. 8).
- [ ] `BasicConfigurationReq` keeps only the IP configuration block. The specification
  allows several, such as KNX addresses (03_08_07, p. 8 and 9).
- [ ] `Selector.Set(false, nil)` creates selector type 0, which 03_08_07 does not define
  (p. 9). Return an error or document it.
- [x] Resolve the length checks marked TODO in `knxnet/router.go`. `RoutingLost` has
  length 4. `RoutingBusy` accepts 4 and 6: the frame has 6 bytes, but the example in
  03_08_05 (p. 19) says 4. [xknx](https://github.com/XKNX/xknx) only accepts 6. Fixed on 2026-12-31.
- [x] `util.Logger` was an unsynchronised global. It is replaced by `util.SetLogger`, which can
  be called at any time. Fixed on 2026-12-29.
- [x] Fix comments with the wrong number, such as `DPT_8006` (8.005). The number, name and use of
  all 204 datapoint types were compared with 03_07_02 v02.02.01. Fixed on 2026-12-29.
- [x] Compare sizes, units, factors, ranges and texts with the KNX master data (project/23, version 340).
  The texts of 1.1200 and 1.1201 were swapped, and 14.024 and code 2 of 20.105 were wrong. Fixed on
  2026-12-31. 1.1200 and 1.1201 are only in 03_07_02 (p. 211), not in the master data.

## 6. Tests

| Package      | Coverage |
|--------------|---------:|
| `knx/knxnet` |   13.2 % |
| `knx`        |   27.5 % |
| `knx/dpt`    |   42.1 % |
| `knx/util`   |   45.8 % |
| `knx/cemi`   |   64.2 % |

- [x] Add a fuzz test for `knxnet.Unpack` (`FuzzUnpack`). It also reaches
  `cemi.Unpack` through routing and tunnelling packets.
- [x] Run `FuzzUnpack` in CI for a short time. It runs for 60 s in its own job.
- [x] Add pack/unpack round trips for every service, see `services_test.go` and `pack_test.go`. A test
  fails if a new service has none. `RoutingLost` and `RoutingBusy` could not be packed before.
- [x] Add pack/unpack round trips for every registered DPT, see `roundtrip_test.go`. New types are covered
  automatically. The values of all numeric types are also compared with a separate decoder, because
  a round trip does not notice an error that `Pack` and `Unpack` have in common.
- [x] `ConnRes` ignored the last four bytes, the connection response data block. It contains the individual
  address that the gateway has assigned to the tunnel. Fixed on 2026-12-31, see `Tunnel.IndividualAddr`.
- [x] Test the router's reaction to `RoutingBusy`.
- [x] Test the sockets over loopback: short lengths, closing, no reader.
- [ ] Add captured frames from real devices for search, description and diagnostics.

## 7. Project and documentation

- [x] `README.md` said Go 1.18 is enough. It now requires 1.27.0, like `go.mod`.
- [x] CI uses only `stable`. This is intended, as older Go versions are not supported.
- [x] Add `govulncheck` to CI. It also runs twice a month with the schedule.
- [x] CI ran twice for pull requests from branches in this repository (`push` on
  all branches plus `pull_request`). `push` is now limited to `main`. Fixed on 2026-12-31.
- [x] Commit the pending `golang.org/x/*` updates; tests pass with them.
- [x] Decide on `knx/secure/`. It has been removed.
- [x] `EXAMPLES.md` described `knxbridge`, which is not in this repository. It now refers to
  [knx-go-examples](https://github.com/mobilarte/knx-go-examples) instead.
- [x] Rewrite `CHANGELOG.md`.
- [x] Tag a new release: v1.1.0.
- [x] Tag a new release: v1.2.0.
- [x] Tag a new release: v1.2.1.
- [x] State in the README that KNX IP Secure and Data Secure are not supported and
  traffic is unencrypted.

## Suggested order

1. Section 1, together with the fuzz tests.
2. The `GroupRouter` buffer: a one-line fix.
3. DPT 9.x, 5.x and 8.x, with round-trip tests.
4. Socket shutdown, then tunnel reconnect.
5. The rest.

## 8. Comparison with chr-fritz/knx-go

Compared on 2026-12-31: [chr-fritz/knx-go](https://github.com/chr-fritz/knx-go) at `b502038`
(one commit after v0.1.0) with this repository at `3aed1e4`. Everything here is [by reading]. Their
code and tests were not run.

It is a new fork of vapourismo/knx-go, which we are based on as well. Apart from the new module name,
only five of its commits change code or tests, all from 2026-12-30. There is no bug fix in it that we lack.

### Their fixes, compared to ours

| Their change | Here |
|--------------|------|
| Lengths of DIBs, additional info, application data and `ConnRes` are checked | Done |
| Manufacturer DIB loses its last two bytes | Done, section 1 |
| TCP frame with a total length below 6 closes the connection | Done, section 1 |
| `UnpackString` checks the length | Done |
| 28.001 rejects data shorter than 2 bytes | Done, and the terminating zero is checked |
| 19.001 added | Exists, with a different API, see below |
| 9.x tests round explicitly, because they failed on arm64 | Not needed, our tests do not use this pattern |

### Worth adopting

- [x] **19.001 lost the date of "24:00:00"** [confirmed]. If a telegram contained a date and 24:00:00,
  `Unpack` moved `Date` to the next day, `String()` printed only the time, and `Pack` marked the date
  as not valid. Fixed on 2026-12-31: `Date` is the day of the telegram, and `SP24` marks its end.
- [x] Add their `malformed_test.go`. Added on 2026-12-31 as `knx/knxnet/malformed_test.go`. All tests passed
  without changes to our code, except for one: it expects that a truncated IP configuration DIB is kept
  as raw data, but we parse this type and return an error. The test now uses manufacturer data.
- [x] A known DIB with an unexpected length made the whole description unusable. The types 3 to 5 are now
  skipped and logged. Still an error: malformed device information or services, which are mandatory,
  and any malformed DIB in a `BasicConfigurationReq`. Fixed on 2026-12-31.
- [x] Add their 19.001 test telegrams, including one that was encoded by Home Assistant. `Unpack` is also
  compared with a field by field decoder, for all dates and times.
- [x] CI: update the actions with Dependabot (`github-actions`), weekly like `gomod`.
- [ ] CI: pin the actions to commit hashes instead of tags such as `v6`.
- [ ] CI: consider CodeQL and the dependency review for pull requests. `govulncheck` covers a part
  of this already.
- [x] CI: they run `push` only for `main` and `feature/*`. Ours is now limited to `main`, see section 7.
- [ ] Consider a workflow that creates a GitHub release for every version tag.
- [x] `knxbridge`: they kept `cmd/knxbridge`. We do not, and it has been removed from `EXAMPLES.md`.

### Different by design

- **19.001**: their type has one field for each part of the telegram and derives nothing. Ours uses
  `time.Time` and derives weekday, working day and summer time. Theirs is closer to the telegram,
  ours is easier to use. `Pack` of an invalid value sends nine zero bytes in theirs.
- **Slow readers**: they start a goroutine for each waiting message. Nothing is dropped, but memory is
  not limited and the order is not guaranteed. We queue 64 messages and drop the rest.
- **Known DIBs**: they keep the types 3 to 5 as raw data, we parse them. If one of them has an
  unexpected length, we skip it, while they return its raw data.
- **Go version**: they support Go 1.17 and later and test nine versions, but only on Linux. We require
  1.27.0 and test on Linux and Windows.
- **API**: they stay compatible with vapourismo/knx-go, so only the import path changes. We have
  breaking changes, see `CHANGELOG.md`.

### Only fixed or available here

They still have these problems of the original code. This could be reported to them.

- Tunnel: heartbeat every 10 s with a reconnect after one failure, requests repeated every 500 ms,
  no reconnect after a socket error, the data endpoint of the server is ignored.
- Router: the wait after `RoutingBusy` is capped at 50 ms, and messages are always resent after
  `RoutingLost`.
- Sockets: the receiver can hang after `Close()`, ends after any read error, and has a buffer of only
  1024 bytes. `Discover` and `DescribeTunnel` spin if the socket fails, and `DescribeTunnel` returns
  `nil, nil` on timeout.
- Datapoint types: 5.001, 5.003, 8.010 and 9.x truncate, 8.003 and 8.004 have the wrong scale, 7.003 and
  7.004 are not scaled, 28.001 does not check the terminating zero.
- `util.Logger` is an unsynchronised global.

They have 175 datapoint types, all of which we have too. We have 29 more, among them 2.001, 2.002,
3.007, 3.008, 5.006, 5.010, 6.001, 9.009, 24.001 and types of 11, 12, 13, 20, 21 and 29. The diagnostic
and basic configuration services and the parsed DIBs for IP configuration and KNX addresses are also
only available here.

### Their open issues

Read on 2026-12-31. All six issues were opened on 2026-12-30, and none has comments. The
state here is [by reading].

| Issue | Here |
|-------|------|
| [#7](https://github.com/chr-fritz/knx-go/issues/7) Reconnect after a connection loss | Mostly done, see below |
| [#8](https://github.com/chr-fritz/knx-go/issues/8) Wrong values and units | Done, but in ms instead of seconds, see below |
| [#9](https://github.com/chr-fritz/knx-go/issues/9) More datapoint types | Done except for most of 20.xxx |
| [#10](https://github.com/chr-fritz/knx-go/issues/10) Require Go 1.27, update dependencies | Done |
| [#11](https://github.com/chr-fritz/knx-go/issues/11) Structured logging with `log/slog` | Open, only the data race is fixed |
| [#12](https://github.com/chr-fritz/knx-go/issues/12) Metrics interface | Open |

There is also a Dependabot pull request (#5) for `golang.org/x/net` v0.55.0. We use v0.65.0.

- [ ] **The application cannot see the state of a tunnel** (#12). A lost connection, a reconnect and
  messages dropped because of a full queue are only logged. When `Inbound()` is closed, the reason is
  not available either. As a first step, add an `Err()` method or a callback to the configuration,
  without a dependency on Prometheus.
- [x] **Reconnecting ended if the gateway denied the connection** (#7), even if `ReconnectTimeout` is
  negative (no limit). Fixed on 2026-12-31 for 27h, no contact to the bus, and 2Eh, requested address
  still in use. Other codes except "no more
  connections" still end the tunnel, which is now documented. They want to try until it is closed.
- [ ] Reconnect attempts have a fixed pause of `ResendInterval` (#7). They plan an increasing, limited
  pause with a random part. This is useful without a time limit, or with many clients.
- [ ] `Send` waits up to `ResponseTimeout` while reconnecting (#7). They want an error at once. Ours is
  intended and documented, but an option or a `context` parameter could help.
- [ ] Consider a `*slog.Logger` in `TunnelConfig` and `RouterConfig` (#11): levels, fields, and a separate
  logger for each connection. We already require a sufficient Go version. It would be a breaking
  change if `util.SetLogger` is removed.
- [x] Add 2.003 to 2.012, 5.100, 9.031, 14.081 and 14.1201 (#9), from 03_07_02 and version 340 of the KNX
  master data. Added on 2026-12-31.
- [ ] Add the missing 20.xxx enumerations, 20.001 to 20.1221 (#9).

**7.003, 7.004, 8.003 and 8.004 will differ from theirs** (#8). They plan to return seconds, we return
milliseconds as in the specification: the raw value 100 of 7.003 is 1 in theirs and 1000 in ours. This
matters for anyone who switches between the libraries. Their wrong units of 7.006 and 9.023 are correct
here.

## 9. New versions of the KNX documents

Compared on 2026-12-31: 03_06_03 EMI/IMI v01.04.02, 03_08_02 Core v01.06.02, 03_08_04 Tunnelling
v01.07.01, 03_08_05 Routing v01.05.02 and 03_08_07 Diagnosis v01.02.02. Nothing in them breaks our
code. Sections above still refer to the versions of that time.

- [x] Check the structure length of `RoutingLost`, it is always 4. `RoutingBusy` can have 6 as in
  the figure or 4 as in the example, see section 5.
- [x] Add the error codes 28h, 2Dh and 2Eh.
- [x] Request a specific individual address when connecting (extended CRI, Tunnelling 5.4.3.2), see
  `TunnelConfig.IndividualAddr`. Only for gateways with version 2 of the tunnelling service. An ABB
  IPR/S with version 1 ignores the request and assigns its own address, `NewTunnel` then returns an error.
  An MDT SCN-IP100.03 with version 2 assigns the requested address, tested through UDP and TCP.
- [x] Extended search, 020Bh and 020Ch (Core 7.6.3 and 7.6.4), with filters for programming mode, MAC
  address and service, and the new DIBs 07h (tunnels) and 08h (medium status, maximum APDU length). Added on
  2027-01-01, see `DiscoverExtended` and `DescribeTunnelExtended`. Tested with an MDT SCN-IP100.03, whose
  tunnel status is always 0. An ABB IPR/S with version 1 does not respond, as expected.
- [x] Tunnelling features, 0422h to 0425h (Tunnelling 3), for example the bus connection status.
  Gateways only report changes after the client has enabled this. Added on 2027-01-01, see
  `Tunnel.GetFeature`, `SetFeature` and `FeatureInfo`. Reading and enabling the reports work with an MDT
  SCN-IP100.03 via UDP and TCP. An ABB IPR/S with version 1 gives `ErrFeaturesNotSupported`. Not tested
  with a device: a reported change, and changing the individual address.

## 10. Secure tunnels of the MDT SCN-IP100.03

On 2027-01-01, a router with firmware R3.06 sent the `TUNNELLING_REQUEST` frames of its secure tunnels without
encryption for a while. We discard them, as 03_08_09 requires, so the tunnel connected but received nothing. Secure
routing was not affected. The tests are described in [SECURE.md](SECURE.md).

- Afternoon: the tunnels work.
- 15:35 to 16:19: none of the 4 tunnels encrypts these frames. A restart and another filter setting do not help.
- 16:37: both applications (router and email) downloaded again with ETS, without other changes.
- From 17:26: all 4 tunnels encrypt them again.

So the download has probably solved it. We do not know the cause, and it can happen again.

xknx has the same problem. Since [#2009](https://github.com/XKNX/xknx/pull/2009), it accepts plain
`TUNNELLING_REQUEST` and `DISCONNECT_REQUEST` frames until the gateway sends the first encrypted
`TUNNELLING_REQUEST`, and logs a warning.

- [x] Download both applications again. Helped on 2027-01-01, try this first if it happens again.
- [ ] Ask the MDT support (support@mdt.de):
  - Can a SCN-IP100.03 be updated from R3.06 to V4.0.9? The
    [product page](https://www.mdt-group.com/products/product-detail/system-devices/system-devices/ip-router.html)
    mentions no limit for the hardware, but we have found no confirmation.
  - Is the problem known, and does V4.0.9 solve it? The download has no release notes.
  - Which version of the ETS application does it need?
- [ ] Update the firmware if MDT confirms it. This needs the web interface and the keys on the device, and resets it
  to factory settings. Before, save the ETS project with the device certificate (FDSK), and note the settings of the
  web interface. Afterwards, download the physical address and the application again. A new keyring is only
  necessary if the keys in the ETS project change.
- [ ] After an update, repeat the tests with the tunnels and with secure routing. The filter of the router must
  allow the group addresses, otherwise nothing is received through routing.
- [ ] If it happens again, consider an option that accepts plain frames like xknx. It must be off by default:
  others in the network could then read and forge telegrams of the tunnel. Only group addresses with KNX Data
  Secure would still be protected.

The router can also assign another tunnel than expected
([Home Assistant #160045](https://github.com/home-assistant/core/issues/160045)). Set
`TunnelConfig.IndividualAddr` to avoid this.
