# KNX Secure

Plan for supporting KNX Secure, as of 2027-01-01. **Nothing of this is implemented yet:** all traffic of
this library is unencrypted and not authenticated.

KNX Secure consists of two independent parts:

- **KNX IP Secure** protects the connection between the client and the gateway (tunnelling), or between
  all devices of a multicast group (routing).
- **KNX Data Secure** protects the telegrams themselves, from the sending to the receiving device. It works
  on the bus as well, and through any gateway that forwards the telegrams.

The main reference is [xknx](https://github.com/XKNX/xknx) (Python, MIT licence), which supports both.

## Steps

Each step can be released on its own. The sizes are those of the code in xknx, without tests. Expect
about the same again for tests.

| Step | Content | Size in xknx | Depends on |
|------|---------|--------------|------------|
| 1. Secure tunnelling | Session, key exchange, login, encrypted frames | 700 lines | |
| 2. Keyring | Read keys and passwords from an ETS export | 600 lines | |
| 3. Data Secure | Encrypted group telegrams | 550 lines | 2 |
| 4. Secure routing | Encrypted multicast with a common clock | 500 lines | 1 (encryption) |

### 1. Secure tunnelling

- [ ] New services in `knx/knxnet`: secure wrapper (0950h), session request (0951h), session response
  (0952h), session authenticate (0953h) and session status (0954h).
- [ ] Cryptography: AES-128 in CBC mode for the message authentication code (MAC) and in CTR mode for
  encryption, X25519 for the key exchange, PBKDF2 for the passwords. All of it is in the Go
  standard library, so no new dependency is needed.
- [ ] A secure session as a wrapper around the TCP socket. It implements `knxnet.Socket`, so most of
  `Tunnel` stays unchanged. As in xknx, only TCP is planned.
- [ ] Options in `TunnelConfig`: user ID, user password and device authentication code.
- [ ] Keepalive messages, and a new session with every reconnect.
- [ ] Discard frames with an old sequence number or a wrong MAC, and plain frames within a session.
- [ ] Without the device authentication code, the client cannot verify the gateway. Decide if this is
  allowed, and document it.

### 2. Keyring

- [ ] Read the `.knxkeys` file that ETS exports, and check its signature.
- [ ] Decrypt the passwords, authentication codes, group keys and the backbone key.
- [ ] Find the user ID and password for a tunnel by its individual address.

Without this step, the values for step 1 have to be copied from ETS by hand.

### 3. Data Secure for group addresses

- [ ] Encrypt and decrypt group telegrams (`S-A_Data`). Group addresses without a key are sent as before.
- [ ] Reject plain telegrams to a group address that has a key.
- [ ] Use the address from `Tunnel.IndividualAddr` as source. The MAC includes it, so 0.0.0 does not work.
- [ ] Check the sequence number of every sender, but store it only after the MAC has been verified.
- [ ] Let the application store the sequence numbers. After a restart, old telegrams could be replayed
  otherwise. xknx does not do this yet.
- [ ] Check that long telegrams work. Encryption adds 13 bytes, so values of 2 bytes and more no longer
  fit into a standard frame.

Not planned: point-to-point communication and commissioning with the tool key. xknx does not
support them either.

### 4. Secure routing

- [ ] New service: timer notify (0955h).
- [ ] A common clock of all devices in the group, which replaces the sequence numbers. This includes
  the first synchronisation, the role of the time keeper and the tolerance for delays. This is the most
  difficult part.
- [ ] Encrypt with the backbone key, as a wrapper around `RouterSocket`.
- [ ] Discard plain frames, except for search and description.

## Test device

An MDT SCN-IP100.03, IP Router with IP Secure and Data Secure, will be used for testing. According to its
[technical manual](https://www.mdt.de/download/MDT_TM_SCN_03_IP_Router%20.pdf) and
[data sheet](https://www.mdt-group.com/fileadmin/user_upload/user_upload/download/MDT_DS_IP_Interface_Router_03.pdf):

- Commissioning the secure functions requires ETS 5.7.2 or later, and the ETS application "IP Router with
  Secure". The application "without Secure" does not have them.
- It has 4 tunnels. Secure tunnelling can be switched on or off for the device.
- Secure and plain routing cannot be mixed: devices with plain KNXnet/IP routing no longer reach it.
- Data Secure supports up to 255 secure group addresses with at most 64 secure devices.
- Long telegrams are supported. The maximum length is not specified, see below for the value we read.

### Setup in ETS

- [ ] Use a separate test project with its own password. Keep the factory key (FDSK) of the device.
- [ ] Activate secure commissioning and secure tunnelling.
- [ ] Note the individual addresses of the tunnels.
- [ ] For step 3, add at least one Data Secure device and one secure group address. Assign the group
  address to the tunnel, so that ETS includes the tunnel as a permitted sender.
- [ ] Export the keyring.

Never commit a real keyring, password or key. Tests in the repository must only use generated values.

### Tests with the device

Before step 1, checked on 2027-01-01 with secure tunnelling off. No group telegrams were sent:

- [x] Search and description. Both work and report version 2 of Core, Device Management, Tunnelling,
  Routing and Remote Configuration. Security (family 09h) has version 1. As specified, it is only part of
  the extended search response, see `DescribeTunnelExtended`.
- [x] Plain tunnel through UDP and TCP. Both connect within 10 ms.
- [x] `TunnelConfig.IndividualAddr`, through UDP and TCP. The gateway assigns the requested address. It
  refuses an address that is in use (2Eh) or is not a tunnelling address (2Dh), both at once.
- The maximum APDU length is 240 bytes, for the tunnels and for the device itself.
- The extended search lists the four tunnels with a status of 0000h, although none was in use. According to
  Core 7.5.4.8, this means neither usable nor free, and the reserved bits should be 1. Do not rely on
  this status to select a tunnel.

For each step:

- [ ] Step 1: connect, send and receive, reconnect, wrong password, wrong authentication code, all 4 tunnels
  in use, no traffic for several minutes.
- [ ] Step 2: read the exported keyring, also with a wrong password.
- [ ] Step 3: send and receive short and long values, wrong key, restart of the client.
- [ ] Step 4: send and receive, delayed frames, start with and without other devices in the group.

## Difficulties

- **Missing documents.** The specifications 03_08_09 KNX IP Secure and 03_03_07 Application Layer (for
  Data Secure) are not available to us yet. With xknx as the only source, we would also copy its mistakes.
- **Test values.** xknx has values and sample keyrings that we can use with attribution. A round trip
  alone is not sufficient, because it does not notice an error on both sides.
- **Data Secure needs ETS.** Devices only accept senders that are configured as secure in the project.
- **Tolerance.** According to xknx, some gateways send plain tunnelling frames within a secure session. We
  should reject them unless a real device requires otherwise.

## Earlier attempt

The branch `feature/add-secure-package` contained about 750 lines for Data Secure. It was deleted on
2027-01-01, because it was not usable as a basis:

- It used the text of the addresses instead of their bytes, so the encryption was wrong.
- It stored a sequence number before the telegram had been verified. A forged telegram could therefore
  block a sender.
- It had no tests and was not connected to the tunnel or the router.
