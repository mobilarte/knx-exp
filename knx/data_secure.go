// Licensed under the MIT license which can be found in the LICENSE file.

package knx

import (
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/internal/datasecure"
	"github.com/mobilarte/knx-exp/knx/util"
)

// Reasons for discarding a telegram, see DataSecureConfig.Rejected.
var (
	// ErrDataSecurePlain indicates a telegram without protection to a secure group address.
	ErrDataSecurePlain = errors.New("telegram to a secure group address is not secure")

	// ErrDataSecureKey indicates a secure telegram to a group address without a key.
	ErrDataSecureKey = errors.New("no key for the group address of a secure telegram")

	// ErrDataSecureSender indicates a secure telegram from a device that is not a known sender.
	ErrDataSecureSender = errors.New("secure telegram from an unknown sender")

	// ErrDataSecureSequence indicates an old sequence number. Somebody may have recorded the telegram and
	// sent it again.
	ErrDataSecureSequence = errors.New("secure telegram has an old sequence number")

	// ErrDataSecureInvalid indicates a telegram that could not be verified or has invalid content. Either
	// the key is wrong, or it has been changed or forged.
	ErrDataSecureInvalid = errors.New("secure telegram is not valid")
)

// DataSecureConfig contains the keys for KNX Data Secure, which protects the telegrams between the devices.
// They are part of the ETS project, see the package keyring.
type DataSecureConfig struct {
	// Keys contains the keys of all secure group addresses, with 16 bytes each. Telegrams to these addresses
	// are always sent encrypted, and received ones without protection are discarded. Other group addresses
	// are not affected.
	Keys map[cemi.GroupAddr][]byte

	// Senders contains all devices whose secure telegrams are accepted, with the last sequence number
	// received from each one. With 0, an attacker can repeat a recorded telegram until the device sends the
	// next one.
	Senders map[cemi.IndividualAddr]uint64

	// NextSequence is the lowest sequence number for sending. It is only necessary if the clock of the
	// computer may be wrong, as the sequence numbers start with the current time otherwise. Devices ignore
	// telegrams whose sequence number is not higher than the last one.
	NextSequence uint64

	// SaveSequence is called with each sequence number received from a sender, before the telegram is
	// delivered. Store them for Senders, so that old telegrams cannot be repeated after a restart. It is
	// also called with our own address and each number before it is sent. It must return quickly,
	// and must not use the tunnel or router.
	SaveSequence func(address cemi.IndividualAddr, sequence uint64)

	// Rejected is called for each telegram that has been discarded, except for repetitions. The reason is
	// one of the ErrDataSecure errors. It must return quickly, and must not use the tunnel or router.
	Rejected func(source cemi.IndividualAddr, destination cemi.GroupAddr, reason error)
}

// String does not reveal the keys, so that they do not end up in a log.
func (config DataSecureConfig) String() string {
	return fmt.Sprintf("{Keys:%d hidden, Senders:%v}", len(config.Keys), config.Senders)
}

// GoString does not reveal the keys, so that they do not end up in a log.
func (config DataSecureConfig) GoString() string {
	return "knx.DataSecureConfig" + config.String()
}

// Sequence numbers count the milliseconds since this time when the tunnel starts. ETS and xknx do the same.
// A restart cannot reuse a number, as the KNX bus transports much less than one telegram per millisecond.
var sequenceEpoch = time.Date(2018, 1, 5, 0, 0, 0, 0, time.UTC)

// dataSecure protects the telegrams of a tunnel or router. A nil pointer leaves all telegrams unchanged.
// 03_03_07 Application Layer v02.01.01 AS.pdf
// 5 Secure Application Layer
type dataSecure struct {
	config  DataSecureConfig
	address cemi.IndividualAddr
	ciphers map[cemi.GroupAddr]*datasecure.Cipher

	// Protects the sequence numbers, and makes sure that there is only one callback at a time.
	mu      sync.Mutex
	next    uint64
	senders map[cemi.IndividualAddr]uint64
}

func newDataSecure(config *DataSecureConfig, address cemi.IndividualAddr, now time.Time) (*dataSecure, error) {
	if config == nil {
		return nil, nil
	}

	ds := &dataSecure{
		config:  *config,
		address: address,
		ciphers: make(map[cemi.GroupAddr]*datasecure.Cipher, len(config.Keys)),
		next:    config.NextSequence,
		senders: maps.Clone(config.Senders),
	}

	if elapsed := now.Sub(sequenceEpoch).Milliseconds(); elapsed > 0 {
		ds.next = max(ds.next, uint64(elapsed))
	}

	if ds.next == 0 {
		return nil, errors.New("KNX Data Secure requires the correct time or NextSequence")
	}

	for group, key := range config.Keys {
		cipher, err := datasecure.NewCipher(key)
		if err != nil {
			return nil, fmt.Errorf("group address %v: %w", group, err)
		}

		ds.ciphers[group] = cipher
	}

	return ds, nil
}

// protect encrypts the message if it is for a secure group address. Tunnels send requests, and routers
// send indications.
func (ds *dataSecure) protect(msg cemi.Message) (cemi.Message, error) {
	if ds == nil {
		return msg, nil
	}

	switch msg := msg.(type) {
	case *cemi.LDataReq:
		if ds.isSecure(&msg.LData) {
			ldata, err := ds.encrypt(msg.LData)
			if err != nil {
				return nil, err
			}

			return &cemi.LDataReq{LData: ldata}, nil
		}
	case *cemi.LDataInd:
		if ds.isSecure(&msg.LData) {
			ldata, err := ds.encrypt(msg.LData)
			if err != nil {
				return nil, err
			}

			return &cemi.LDataInd{LData: ldata}, nil
		}
	}

	return msg, nil
}

func (ds *dataSecure) isSecure(ldata *cemi.LData) bool {
	return ldata.Control2.IsGroupAddr() && ds.ciphers[cemi.GroupAddr(ldata.Destination)] != nil
}

// encrypt protects a telegram to a secure group address.
func (ds *dataSecure) encrypt(secure cemi.LData) (cemi.LData, error) {
	if ds.address == 0 {
		return secure, errors.New("sending with KNX Data Secure requires an individual address")
	}

	app, ok := secure.Data.(*cemi.AppData)
	if !ok || !app.Command.IsGroupCommand() || app.Numbered {
		return secure, errors.New("message cannot be sent to a secure group address")
	}

	// One byte for the lower part of the command.
	if limit := cemi.MaxDataLength - datasecure.Overhead - 2; len(app.Data) > limit {
		return secure, fmt.Errorf("data of %d bytes exceeds the maximum of %d bytes for KNX Data Secure",
			len(app.Data), limit)
	}

	secure.Source = ds.address

	if 1+datasecure.Overhead+1+max(len(app.Data), 1) <= maxStandardData {
		secure.Control1 |= cemi.Control1StdFrame
	} else {
		secure.Control1 &^= cemi.Control1StdFrame
	}

	sequence, err := ds.nextSequence()
	if err != nil {
		return secure, err
	}

	cipher := ds.ciphers[cemi.GroupAddr(secure.Destination)]

	data, err := cipher.Seal(secureHeader(&secure), datasecure.ControlEncrypted, sequence, packCommand(app))
	if err != nil {
		return secure, err
	}

	secure.Data = &cemi.AppData{Command: cemi.Escape, Data: append([]byte{secureCommand}, data...)}

	return secure, nil
}

// nextSequence returns a number for sending. It counts even if sending fails.
// 5.3.1 Runtime handling
func (ds *dataSecure) nextSequence() (uint64, error) {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if ds.next > datasecure.MaxSequence {
		return 0, errors.New("sequence numbers of KNX Data Secure are used up")
	}

	sequence := ds.next
	ds.next++

	if ds.config.SaveSequence != nil {
		ds.config.SaveSequence(ds.address, sequence)
	}

	return sequence, nil
}

// unprotect decrypts a received message. It returns nil if the message must be discarded.
func (ds *dataSecure) unprotect(msg cemi.Message) cemi.Message {
	ind, ok := msg.(*cemi.LDataInd)
	if ds == nil || !ok || !ind.Control2.IsGroupAddr() || ind.Destination == 0 {
		return msg
	}

	ds.mu.Lock()
	defer ds.mu.Unlock()

	group := cemi.GroupAddr(ind.Destination)

	app, err := ds.open(ind, ds.ciphers[group])
	if err != nil {
		util.Log(ds, "Discarding telegram from %v to %v: %v", ind.Source, group, err)

		if ds.config.Rejected != nil && !errors.Is(err, errRepetition) {
			ds.config.Rejected(ind.Source, group, err)
		}

		return nil
	}

	plain := *ind
	plain.Data = app

	return &plain
}

var errRepetition = errors.New("secure telegram is a repetition")

// open returns the verified content. The caller must hold mu.
// 5.5.3.2 Reception - T_Data_Group.ind
func (ds *dataSecure) open(ind *cemi.LDataInd, cipher *datasecure.Cipher) (cemi.TransportUnit, error) {
	app, ok := ind.Data.(*cemi.AppData)
	secure := ok && app.Command == cemi.Escape && len(app.Data) > 0 && app.Data[0] == secureCommand

	switch {
	case !secure && cipher == nil:
		return ind.Data, nil
	case !secure:
		return nil, ErrDataSecurePlain
	case cipher == nil:
		return nil, ErrDataSecureKey
	}

	sequence, err := datasecure.Parse(app.Data[1:])
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDataSecureInvalid, err)
	}

	last, known := ds.senders[ind.Source]

	switch {
	case !known:
		return nil, ErrDataSecureSender
	case sequence == last && sequence != 0:
		return nil, errRepetition
	case sequence <= last:
		return nil, ErrDataSecureSequence
	}

	data, err := cipher.Open(secureHeader(&ind.LData), app.Data[1:])
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDataSecureInvalid, err)
	}

	// Only now it is certain that the number is from the sender. Otherwise, a forged telegram could block it.
	ds.senders[ind.Source] = sequence

	if ds.config.SaveSequence != nil {
		ds.config.SaveSequence(ind.Source, sequence)
	}

	plain, err := unpackCommand(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDataSecureInvalid, err)
	}

	return plain, nil
}

const (
	// Lower part of the command for secure telegrams (3F1h). The upper part is cemi.Escape.
	secureCommand = 0x31

	// Maximum length of the application data in a standard frame.
	maxStandardData = 15
)

func secureHeader(ldata *cemi.LData) datasecure.Header {
	header := datasecure.Header{
		Source: uint16(ldata.Source), Destination: ldata.Destination,
		AddressType: uint8(ldata.Control2 & cemi.Control2GroupAddr),
	}

	// Standard frames do not have a format field.
	if ldata.Control1&cemi.Control1StdFrame == 0 {
		header.AddressType |= uint8(ldata.Control2) & 0x0f
	}

	if app, ok := ldata.Data.(*cemi.AppData); ok {
		header.Transport = app.SeqNumber & 15 << 2
		if app.Numbered {
			header.Transport |= 1 << 6
		}
	}

	return header
}

// packCommand returns the command and the data as in a frame.
func packCommand(app *cemi.AppData) []byte {
	buffer := make([]byte, app.Size())
	app.Pack(buffer)

	return buffer[1:]
}

func unpackCommand(data []byte) (*cemi.AppData, error) {
	if len(data) < 2 || data[0]&^3 != 0 {
		return nil, errors.New("content has an invalid format")
	}

	app := &cemi.AppData{Command: cemi.APCI(data[0]<<2 | data[1]>>6), Data: data[1:]}
	app.Data[0] &= 63

	if !app.Command.IsGroupCommand() {
		return nil, errors.New("content is not a group command")
	}

	return app, nil
}
