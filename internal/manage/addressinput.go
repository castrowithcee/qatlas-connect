package manage

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// Errors of ComposeAddress. None quotes what was typed, which may hold a pasted secret.
var (
	ErrAddressHostIsURL   = errors.New("the server name must not be a whole address with a scheme")
	ErrAddressHostHasPort = errors.New("the server name must not hold a port")
	ErrAddressHostHasPath = errors.New("the server name must not hold a path")
	ErrAddressForm        = errors.New("the encryption is none an address can have")
	ErrAddressPort        = errors.New("the port must be a number from 1 to 65535")
)

// AddressInput is an address of a service as a person types it: the server name and port their provider names,
// and the form chosen. Host of an https address may end in a path.
type AddressInput struct {
	Form       config.AddressForm
	Host, Port string
}

// ComposeAddress returns the text a configuration stores for in, "" for an empty server name. An empty port
// stands for the default of the form. What else a valid address needs is the core's validation.
func ComposeAddress(in AddressInput) (string, error) {
	host, port := strings.TrimSpace(in.Host), strings.TrimSpace(in.Port)
	if host == "" {
		return "", nil
	}
	if in.Form.Port() == 0 {
		return "", ErrAddressForm
	}
	if strings.Contains(host, "://") {
		return "", ErrAddressHostIsURL
	}
	path := ""
	if i := strings.IndexByte(host, '/'); i >= 0 {
		if in.Form != config.AddressHTTPS {
			return "", ErrAddressHostHasPath
		}
		host, path = host[:i], host[i:]
	}
	bare := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if ip, err := netip.ParseAddr(bare); err == nil && ip.Is6() {
		host = "[" + bare + "]"
	} else if strings.Contains(host, ":") {
		return "", ErrAddressHostHasPort
	}
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", ErrAddressPort
		}
		host += ":" + port
	}
	return string(in.Form) + "://" + host + path, nil
}

// SplitAddress is the parts of a stored address of declared; false for one that is no address of it.
func SplitAddress(raw string, declared config.AddressMetadata) (AddressInput, bool) {
	address, err := config.ParseAddress(raw, declared.Forms)
	if err != nil {
		return AddressInput{}, false
	}
	return AddressInput{Form: address.Form, Host: address.Host + address.Path, Port: strconv.Itoa(address.Port)}, true
}
