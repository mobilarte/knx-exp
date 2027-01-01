// Licensed under the MIT license which can be found in the LICENSE file.

// Package keyring reads the keyring of an ETS project, a file with the extension .knxkeys. It contains the
// passwords and keys for KNX Secure.
//
// There is no public specification of the file. This package is based on the behaviour of xknx
// (https://github.com/XKNX/xknx).
package keyring

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mobilarte/knx-exp/knx"
	"github.com/mobilarte/knx-exp/knx/cemi"
	"github.com/mobilarte/knx-exp/knx/knxnet"
)

// ErrSignature is returned if the password is wrong or if the file has been changed after the export. The
// signature depends on both, so it is not possible to tell which one it is.
var ErrSignature = errors.New("keyring signature does not match, wrong password or modified file")

// Highest sequence number, as it has 48 bits.
const maxSequence = 1<<48 - 1

const hidden = "(hidden)"

// Password is a decrypted password or code. Convert it with string(password) to use it. String hides it,
// so that it does not end up in a log.
type Password string

// String does not reveal the password.
func (Password) String() string { return hidden }

// GoString does not reveal the password.
func (Password) GoString() string { return hidden }

// Key is a decrypted AES-128 key. Convert it with []byte(key) to use it. String hides it, so that it does
// not end up in a log.
type Key []byte

// String does not reveal the key.
func (Key) String() string { return hidden }

// GoString does not reveal the key.
func (Key) GoString() string { return hidden }

// InterfaceType is the type of an Interface.
type InterfaceType string

// Known types of interfaces.
const (
	InterfaceTunneling InterfaceType = "Tunneling"
	InterfaceUSB       InterfaceType = "USB"
)

// A Keyring contains the decrypted content of a keyring file. The keys and passwords are only hidden when
// it is printed, not when it is encoded, for example as JSON.
type Keyring struct {
	// Project is the name of the ETS project.
	Project string

	// CreatedBy is the version of ETS.
	CreatedBy string

	// Created is the text from the file. ETS does not mention the time zone.
	Created string

	// Backbone is for secure routing. It is nil if the project does not use it.
	Backbone *Backbone

	Interfaces []Interface
	Groups     []Group
	Devices    []Device
}

// String describes the keyring without its keys and passwords.
func (ring Keyring) String() string {
	return fmt.Sprintf("{Project:%q CreatedBy:%q Created:%s Interfaces:%d Groups:%d Devices:%d}",
		ring.Project, ring.CreatedBy, ring.Created, len(ring.Interfaces), len(ring.Groups), len(ring.Devices))
}

// Backbone contains the settings for secure routing.
type Backbone struct {
	MulticastAddress string
	Latency          time.Duration
	Key              Key
}

// String does not reveal the key.
func (backbone Backbone) String() string {
	return fmt.Sprintf("{MulticastAddress:%s Latency:%v}", backbone.MulticastAddress, backbone.Latency)
}

// SecureConfig returns the settings for knx.RouterConfig.
func (backbone *Backbone) SecureConfig() (*knxnet.SecureRouterConfig, error) {
	if backbone == nil || len(backbone.Key) == 0 {
		return nil, errors.New("keyring does not contain a key for secure routing")
	}

	return &knxnet.SecureRouterConfig{BackboneKey: backbone.Key, Latency: backbone.Latency}, nil
}

// An Interface is a tunnel or a USB interface.
type Interface struct {
	Type    InterfaceType
	Address cemi.IndividualAddr

	// Host is the address of the gateway that provides the tunnel. It is 0 for USB interfaces.
	Host cemi.IndividualAddr

	// UserID is 0 if the interface does not use KNX IP Secure.
	UserID   uint8
	Password Password

	// DeviceAuthenticationCode belongs to the gateway.
	DeviceAuthenticationCode Password

	// Groups are the secure group addresses that are assigned to the interface.
	Groups []InterfaceGroup
}

// InterfaceGroup lists the devices that may send to a secure group address.
type InterfaceGroup struct {
	Address cemi.GroupAddr
	Senders []cemi.IndividualAddr
}

// A Group is a group address with KNX Data Secure.
type Group struct {
	Address cemi.GroupAddr
	Key     Key
}

// A Device is a device with KNX Secure. Its tool key, factory key (FDSK) and management password are
// left out, as they are only necessary for changing its configuration.
type Device struct {
	Address cemi.IndividualAddr

	// SequenceNumber is the last one of KNX Data Secure that ETS knows. It is 0 if there is none.
	SequenceNumber uint64
}

// Load reads and decrypts the file. The password is the one that was chosen for the export in ETS. Loading
// takes some time, because the password is protected against guessing.
func Load(path, password string) (*Keyring, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return Parse(data, password)
}

// Parse decrypts the content of a keyring file, see Load.
func Parse(data []byte, password string) (*Keyring, error) {
	key, err := deriveKey(password)
	if err != nil {
		return nil, err
	}

	return parse(data, key)
}

func parse(data, key []byte) (*Keyring, error) {
	// Windows programs may start the file with a byte order mark.
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))

	crypt, err := newDecrypter(data, key)
	if err != nil {
		return nil, err
	}

	var file xmlKeyring
	if err := xml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("keyring is not valid: %w", err)
	}

	return file.convert(crypt)
}

// Tunnel finds the tunnel with the given individual address.
func (ring *Keyring) Tunnel(address cemi.IndividualAddr) (*Interface, error) {
	for i := range ring.Interfaces {
		if ring.Interfaces[i].Type == InterfaceTunneling && ring.Interfaces[i].Address == address {
			return &ring.Interfaces[i], nil
		}
	}

	return nil, fmt.Errorf("keyring does not contain tunnel %v", address)
}

// Tunnels returns all tunnels of the gateway with the given individual address.
func (ring *Keyring) Tunnels(host cemi.IndividualAddr) []Interface {
	var tunnels []Interface

	for _, iface := range ring.Interfaces {
		if iface.Type == InterfaceTunneling && iface.Host == host {
			tunnels = append(tunnels, iface)
		}
	}

	return tunnels
}

// SecureConfig returns the credentials for knx.TunnelConfig. Use the Address of the interface as
// IndividualAddr of the configuration, because the gateway may assign another address otherwise.
func (iface *Interface) SecureConfig() (*knxnet.SecureConfig, error) {
	if iface.Type != InterfaceTunneling || iface.UserID == 0 {
		return nil, fmt.Errorf("interface %v does not use secure tunnelling", iface.Address)
	}

	return &knxnet.SecureConfig{
		UserID:                   iface.UserID,
		Password:                 string(iface.Password),
		DeviceAuthenticationCode: string(iface.DeviceAuthenticationCode),
	}, nil
}

// DataSecureConfig returns the keys and senders for knx.TunnelConfig. The address is the one of the interface,
// which must also be the IndividualAddr of the configuration. Only devices that may send to one of its group
// addresses are accepted as senders.
//
// The keys of all secure group addresses are included, so that no telegram is sent without encryption by
// mistake. Other devices ignore telegrams from interfaces that the group address is not assigned to.
func (ring *Keyring) DataSecureConfig(address cemi.IndividualAddr) (*knx.DataSecureConfig, error) {
	index := slices.IndexFunc(ring.Interfaces, func(iface Interface) bool { return iface.Address == address })
	if index < 0 {
		return nil, fmt.Errorf("keyring does not contain interface %v", address)
	}

	if len(ring.Interfaces[index].Groups) == 0 {
		return nil, fmt.Errorf("no secure group address is assigned to interface %v", address)
	}

	config := &knx.DataSecureConfig{
		Keys:    make(map[cemi.GroupAddr][]byte, len(ring.Groups)),
		Senders: make(map[cemi.IndividualAddr]uint64),
	}

	for _, group := range ring.Groups {
		config.Keys[group.Address] = group.Key
	}

	for _, group := range ring.Interfaces[index].Groups {
		for _, sender := range group.Senders {
			config.Senders[sender] = 0
		}
	}

	for _, device := range ring.Devices {
		if _, ok := config.Senders[device.Address]; ok {
			config.Senders[device.Address] = device.SequenceNumber
		}
	}

	return config, nil
}

// The structure of the file. Encrypted values are encoded with Base64.
type xmlKeyring struct {
	XMLName    xml.Name       `xml:"Keyring"`
	Project    string         `xml:"Project,attr"`
	CreatedBy  string         `xml:"CreatedBy,attr"`
	Created    string         `xml:"Created,attr"`
	Backbone   *xmlBackbone   `xml:"Backbone"`
	Interfaces []xmlInterface `xml:"Interface"`
	Groups     []xmlGroup     `xml:"GroupAddresses>Group"`
	Devices    []xmlDevice    `xml:"Devices>Device"`
}

type xmlBackbone struct {
	MulticastAddress string `xml:"MulticastAddress,attr"`
	Latency          string `xml:"Latency,attr"`
	Key              string `xml:"Key,attr"`
}

type xmlInterface struct {
	Type           string     `xml:"Type,attr"`
	Address        string     `xml:"IndividualAddress,attr"`
	Host           string     `xml:"Host,attr"`
	UserID         string     `xml:"UserID,attr"`
	Password       string     `xml:"Password,attr"`
	Authentication string     `xml:"Authentication,attr"`
	Groups         []xmlGroup `xml:"Group"`
}

// Group elements have either Senders or a Key.
type xmlGroup struct {
	Address string `xml:"Address,attr"`
	Senders string `xml:"Senders,attr"`
	Key     string `xml:"Key,attr"`
}

type xmlDevice struct {
	Address        string `xml:"IndividualAddress,attr"`
	SequenceNumber string `xml:"SequenceNumber,attr"`
}

func (file *xmlKeyring) convert(crypt *decrypter) (*Keyring, error) {
	ring := &Keyring{Project: file.Project, CreatedBy: file.CreatedBy, Created: file.Created}

	if file.Backbone != nil {
		backbone, err := file.Backbone.convert(crypt)
		if err != nil {
			return nil, fmt.Errorf("keyring backbone: %w", err)
		}

		ring.Backbone = backbone
	}

	for _, entry := range file.Interfaces {
		iface, err := entry.convert(crypt)
		if err != nil {
			return nil, fmt.Errorf("keyring interface %q: %w", entry.Address, err)
		}

		ring.Interfaces = append(ring.Interfaces, iface)
	}

	for _, entry := range file.Groups {
		group, err := entry.convert(crypt)
		if err != nil {
			return nil, fmt.Errorf("keyring group address %q: %w", entry.Address, err)
		}

		ring.Groups = append(ring.Groups, group)
	}

	for _, entry := range file.Devices {
		device, err := entry.convert()
		if err != nil {
			return nil, fmt.Errorf("keyring device %q: %w", entry.Address, err)
		}

		ring.Devices = append(ring.Devices, device)
	}

	return ring, nil
}

func (entry *xmlBackbone) convert(crypt *decrypter) (*Backbone, error) {
	backbone := &Backbone{MulticastAddress: entry.MulticastAddress}

	if entry.Latency != "" {
		latency, err := strconv.ParseUint(entry.Latency, 10, 32)
		if err != nil {
			return nil, err
		}

		backbone.Latency = time.Duration(latency) * time.Millisecond
	}

	// Without secure routing, there may be a backbone without a key.
	if entry.Key != "" {
		key, err := crypt.key(entry.Key)
		if err != nil {
			return nil, err
		}

		backbone.Key = key
	}

	return backbone, nil
}

func (entry *xmlInterface) convert(crypt *decrypter) (iface Interface, err error) {
	iface.Type = InterfaceType(entry.Type)

	if iface.Address, err = cemi.NewIndividualAddrString(entry.Address); err != nil {
		return iface, err
	}

	if entry.Host != "" {
		if iface.Host, err = cemi.NewIndividualAddrString(entry.Host); err != nil {
			return iface, err
		}
	}

	if entry.UserID != "" {
		userID, err := strconv.ParseUint(entry.UserID, 10, 8)
		if err != nil {
			return iface, err
		}

		iface.UserID = uint8(userID)
	}

	if iface.Password, err = crypt.password(entry.Password); err != nil {
		return iface, err
	}

	if iface.DeviceAuthenticationCode, err = crypt.password(entry.Authentication); err != nil {
		return iface, err
	}

	for _, groupEntry := range entry.Groups {
		address, err := cemi.NewGroupAddrString(groupEntry.Address)
		if err != nil {
			return iface, err
		}

		group := InterfaceGroup{Address: address}

		for text := range strings.FieldsSeq(groupEntry.Senders) {
			sender, err := cemi.NewIndividualAddrString(text)
			if err != nil {
				return iface, err
			}

			group.Senders = append(group.Senders, sender)
		}

		iface.Groups = append(iface.Groups, group)
	}

	return iface, nil
}

func (entry *xmlGroup) convert(crypt *decrypter) (group Group, err error) {
	if group.Address, err = cemi.NewGroupAddrString(entry.Address); err != nil {
		return group, err
	}

	group.Key, err = crypt.key(entry.Key)

	return group, err
}

func (entry *xmlDevice) convert() (device Device, err error) {
	if device.Address, err = cemi.NewIndividualAddrString(entry.Address); err != nil {
		return device, err
	}

	if entry.SequenceNumber == "" {
		return device, nil
	}

	device.SequenceNumber, err = strconv.ParseUint(entry.SequenceNumber, 10, 64)
	if err == nil && device.SequenceNumber > maxSequence {
		err = fmt.Errorf("sequence number %d is too high", device.SequenceNumber)
	}

	return device, err
}
