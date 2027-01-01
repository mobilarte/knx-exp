# KNX Secure

Plan for supporting KNX Secure, as of 2027-01-01. **All four steps are
implemented.** Without `Secure` and `DataSecure` in `TunnelConfig` or `RouterConfig`, all traffic of this library
is unencrypted and not authenticated. No security expert has reviewed the code.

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
| 1. Secure tunnelling (done) | Session, key exchange, login, encrypted frames | 700 lines | |
| 2. Keyring (done) | Read keys and passwords from an ETS export | 600 lines | |
| 3. Data Secure (done) | Encrypted group telegrams | 550 lines | 2 |
| 4. Secure routing (done) | Encrypted multicast with a common clock | 500 lines | 1 (encryption) |

### 1. Secure tunnelling

Added on 2027-01-01, see `TunnelConfig.Secure`, `knxnet.SecureConfig` and `knxnet.DialTunnelSecure`. It follows
03_08_09 KNX IP Secure v01.01.02, and the tests contain the examples of its annex A.

- [x] New services in `knx/knxnet`: secure wrapper (0950h), session request (0951h), session response
  (0952h), session authenticate (0953h) and session status (0954h).
- [x] Cryptography in `knx/internal/ipsecure`: AES-128 in CBC mode for the message authentication code (MAC)
  and in CTR mode for encryption, X25519 for the key exchange, PBKDF2 for the passwords. All of it is
  from the Go standard library.
- [x] A secure session as a wrapper around the TCP socket, `knxnet.SecureSocket`. The specification does not
  allow UDP.
- [x] Options in `TunnelConfig`: user ID, user password and device authentication code. They are not shown
  when the configuration is printed.
- [x] Keepalive messages every 15 seconds without other traffic, and a new session with every reconnect. The
  tunnel ends if the gateway then rejects the password.
- [x] Discard frames with an old sequence number or a wrong MAC, and plain frames within a session.
- [x] Without the device authentication code, the client cannot verify the gateway. This is an error, unless
  `SkipDeviceAuthentication` is set.

The specification does not mention the character encoding of passwords. We use ISO 8859-1 like xknx, and
reject other characters. Not tested with a device.

### 2. Keyring

Added on 2027-01-01, see the package `knx/keyring`.

- [x] Read the `.knxkeys` file that ETS exports, and check its signature. A file with a wrong signature is
  always rejected.
- [x] Decrypt the passwords, authentication codes, group keys and the backbone key. They are not shown when
  the keyring is printed.
- [x] Find the user ID and password for a tunnel by its individual address.
- [x] Leave out the tool keys, factory keys (FDSK) and management passwords, as we do not need them.

The tests use sample files and expected values from xknx. Calimero (Java) reads the file in the same way. One
case is not tested with a real file: texts of more than 255 bytes, for example a long list of senders. xknx
cannot read them, and we follow Calimero.

### 3. Data Secure for group addresses

Added on 2027-01-01, see `DataSecureConfig` and `Keyring.DataSecureConfig`. It follows
03_03_07 Application Layer v02.01.01, chapter 5, and the tests contain the two examples for `S-A_Data` of its
annex C.

- [x] Encrypt and decrypt group telegrams (`S-A_Data`). Group addresses without a key are sent as before.
- [x] Receive both types: with encryption, and with authentication only (5.1.3.4 and 5.1.3.5). We always send
  with encryption.
- [x] Reject plain telegrams to a group address that has a key. 03_03_07 passes them on, marked as not
  secure, and leaves the decision to the layers above. xknx rejects them, too.
- [x] Reject secure telegrams from unknown senders, to group addresses without a key, with the tool key or
  with reserved values in the control field (5.1.3.4.2, 5.2.1.1 and 5.5.3.2).
- [x] Use the address of the tunnel as source, because the MAC includes it. `TunnelConfig.IndividualAddr` is
  therefore required.
- [x] Receiving: accept a telegram only if its sequence number is higher than the last valid one of this
  sender. Ignore an equal number as a repetition, and report a lower one as an error. Store the number only
  after the MAC has been verified (5.3.1).
- [x] Sending: one sequence number for all group addresses, never 0. It increases with each telegram, even
  if sending fails, and stops at FFFFFFFFFFFFh instead of starting again (5.3.1).
- [x] Start sending with a number based on the current time, like ETS and xknx. This survives a restart
  without storing anything, if the clock is correct. Otherwise, use `NextSequence`.
- [x] Let the application store the numbers of the senders with `SaveSequence`. Without this, telegrams that
  were recorded after the export of the keyring can be repeated once after a restart.
- [x] Report discarded telegrams and the reason with `Rejected`.
- [x] Long telegrams. Encryption adds 13 bytes, so values of 2 bytes and more no longer fit into a standard
  frame. The limit is 242 bytes. Not tested with a device.
- [x] Routing, with and without step 4. `RouterConfig.IndividualAddr` must be an address that the receivers
  know as a sender. ETS only offers this for the tunnels and devices of the project.

Not planned: point-to-point communication and commissioning with the tool key. xknx does not
support them either. This includes the service that synchronises sequence numbers (`S-A_Sync`, 5.3.2), which
is not defined for group communication.

### 4. Secure routing

Added on 2027-01-01, see `RouterConfig.Secure`, `knxnet.ListenRouterSecure` and `Backbone.SecureConfig`. It
follows 03_08_09 KNX IP Secure v01.01.02, chapter 2.2.2, and the tests contain the examples of its annex A.5
and A.6.

- [x] New service: timer notify (0955h).
- [x] A common time of all devices in the group, which replaces the sequence numbers. The tests cover every
  row of the transition table in 2.2.2.3.2.7, for time keepers and time followers.
- [x] Ask the group for its time at the start, and discard all telegrams until it is certain. This takes up to
  3.3 times the latency if no device answers.
- [x] Encrypt with the backbone key, as a wrapper around `RouterSocket`.
- [x] Discard plain packets. Search and description use other sockets, and are not affected.
- [x] Use a random serial number for each socket. All members encrypt with the same key, so two clients with
  the same number could weaken the encryption.
- [x] Let the application store the time with `Router.SecureTime` and `SecureRouterConfig.InitialTime`. This is
  only important if no other device is active at the start.

A wrong backbone key does not lead to an error, as this looks the same as an empty network.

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
- [x] Activate secure commissioning and secure tunnelling.
- [x] Note the individual addresses of the tunnels.
- [x] For step 3, add at least one Data Secure device and one secure group address. Assign the group
  address to the tunnel, so that ETS includes the tunnel as a permitted sender.
- [x] Export the keyring.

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

- [x] Step 1, tested on 2027-01-01 with user 2:
  - [x] Connect within 0.8 seconds, and reconnect after the connection has been cut.
  - [x] Wrong password, unknown user and wrong authentication code. Each gives the expected error.
  - [x] No traffic for 95 seconds except for our keepalive messages.
  - [x] Plain tunnels are refused with 22h (connection type) while secure tunnelling is active.
  - [x] The user may request the address of its own tunnel. Other addresses are refused with 28h. Without a
    request, the gateway assigns another address than the one in ETS, so `IndividualAddr` should be set.
  - [x] Send and receive group telegrams, together with step 3.
  - [x] All 4 tunnels in use at the same time, each with its own user and address.
- [x] Step 2, tested on 2027-01-01 with a keyring from ETS 6.4.1:
  - [x] Read the keyring. A wrong password gives the expected error.
  - [x] Connect to all 4 tunnels with the credentials from the keyring.
- [x] Step 3, tested on 2027-01-01 with two secure group addresses of the MDT:
  - [x] Read a value, write it, and receive the change that the device reports. Also after many restarts.
  - [x] The device does not answer without encryption, with a wrong key, or through a tunnel that the group
    address is not assigned to. There is no error message in these cases.
  - [x] Telegrams with an old sequence number are discarded.
  - The `SequenceNumber` in the keyring is the last one that the device has sent, so it is a suitable start.
  - The first two attempts got no answer. We could not reproduce this, and all later ones worked.
  - [x] Receive a long value (19.001, 8 bytes), together with step 4.
  - [x] Read a long value, through secure routing.
  - [x] Read a long value through a tunnel.
- [x] Step 4, tested on 2027-01-01 with the backbone key from the keyring:
  - [x] Join the group of the MDT within 0.3 seconds. Its answer has the correct MAC.
  - [x] The group time stays within 1 ms during 11 minutes.
  - [x] Receive a group telegram with KNX Data Secure inside of secure routing.
  - The router only forwards a group address if its filter allows it. We received nothing until it was set to
    route everything. There is no error message in this case.
  - [x] Send a group telegram. The device answered 23 of 24 reads, usually within 25 ms. Only the very first
    one got no answer, as in step 3.
  - Delayed and repeated frames, and the start without other devices, are only covered by our own tests.

Problem with the device: later on 2027-01-01, the MDT sent the `TUNNELLING_REQUEST` frames of all 4 secure tunnels
without encryption, although the session and the connect response were encrypted and plain tunnels were refused. We
discard such frames, so nothing was received through a tunnel. The code that had worked before (step 3) showed the
same. Neither a restart of the device nor the previous setting of its filter helped. After downloading both
applications of the device again, all 4 tunnels were encrypted and worked. The cause is not known, see section 10 of
[TODO.md](TODO.md).

## Difficulties

- **Keyring without a specification.** None of our KNX documents describes the `.knxkeys` file. We
  only know it from xknx and Calimero. A new version of ETS may change it.
- **Test values.** The specifications contain examples for steps 1 and 3. For the keyring, xknx has samples
  that we can use with attribution. A round trip alone is not sufficient, because it does not notice an
  error on both sides.
- **Data Secure needs ETS.** Devices only accept senders that are configured as secure in the project.
- **Tolerance.** According to xknx, some gateways send plain tunnelling frames within a secure session. We
  discard them, as the specification requires.

## Earlier attempt

The branch `feature/add-secure-package` contained about 750 lines for Data Secure. It was deleted on
2027-01-01, because it was not usable as a basis:

- It used the text of the addresses instead of their bytes, so the encryption was wrong.
- It stored a sequence number before the telegram had been verified. A forged telegram could therefore
  block a sender.
- It had no tests and was not connected to the tunnel or the router.
