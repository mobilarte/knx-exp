# knx-exp

[![Check](https://github.com/mobilarte/knx-exp/actions/workflows/check.yaml/badge.svg?branch=main)](https://github.com/mobilarte/knx-exp/actions/workflows/check.yaml)
[![GoDoc](https://godoc.org/github.com/mobilarte/knx-exp?status.svg)](https://godoc.org/github.com/mobilarte/knx-exp)

This repository is **experimental** and it is only tested against the 
latest stable version of Go.

The repository was created in 2022, based on the excellent work by 
Ole Krüger [knx-go](https://github.com/vapourismo/knx-go), which is not maintained anymore.
It was not created as a fork, because it was meant to be temporary.

## Packages

The package structure is the same as in the original repository.

 Package           | Description
-------------------|--------------------------------
 **knx**           | Abstractions to communicate with KNXnet/IP servers
 **knx/knxnet**    | KNXnet/IP protocol services
 **knx/dpt**       | Datapoint types
 **knx/cemi**      | cEMI-encoded frames
 **knx/keyring**   | Keyrings (`.knxkeys`) exported from ETS

## Security

Tunnels and routing can be encrypted with KNX IP Secure, and telegrams to secure group addresses with KNX
Data Secure, see `Secure` and `DataSecure` in `TunnelConfig` and `RouterConfig`. The package `knx/keyring`
reads the keys and passwords from an ETS keyring. Without these settings, all traffic is unencrypted and not
authenticated.

**KNX Secure is new and has not been reviewed by an independent security expert.** Keep this in mind before you
rely on it, see [SECURE.md](SECURE.md).

## Requirements

Go 1.27.0 or later is required. Older versions are not supported.
