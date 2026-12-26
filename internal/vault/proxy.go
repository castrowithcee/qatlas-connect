package vault

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

const (
	maxProxyLength           = 2048
	maxProxyExceptionsLength = 4096
	// maskedPassword is what url.URL.Redacted shows in place of a password.
	maskedPassword = "xxxxx"
)

// validateProxy reports why the proxy settings of s cannot be stored. No error carries the address, which may
// hold a password.
func (s Settings) validateProxy() error {
	if s.Proxy != "" {
		if err := validateProxyAddress(s.Proxy); err != nil {
			return err
		}
	}
	switch {
	case len(s.ProxyExceptions) > maxProxyExceptionsLength:
		return fmt.Errorf("the proxy exceptions are longer than %d bytes", maxProxyExceptionsLength)
	case strings.ContainsFunc(s.ProxyExceptions, unicode.IsControl):
		return errors.New("the proxy exceptions must not hold control characters")
	case s.ProxyExceptions != "" && s.Proxy == "":
		return errors.New("proxy exceptions need a proxy address")
	case s.EnvironmentProxy && s.Proxy != "":
		return errors.New("a proxy address and the environment proxy exclude each other; keep one of them")
	}
	return nil
}

func validateProxyAddress(address string) error {
	if len(address) > maxProxyLength {
		return fmt.Errorf("the proxy address is longer than %d bytes", maxProxyLength)
	}
	invalid := errors.New("the proxy address is an http, https or socks5 URL with a host, such as " +
		"http://proxy.example:3128, without path, query or fragment")
	u, err := url.Parse(address)
	if err != nil || strings.ContainsFunc(address, unicode.IsControl) || strings.Contains(address, "#") {
		return invalid
	}
	if u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" || u.Opaque != "" || u.Hostname() == "" ||
		u.Path != "" || u.RawQuery != "" || u.ForceQuery {
		return invalid
	}
	if password, ok := u.User.Password(); ok && password == maskedPassword {
		return errors.New("the proxy password is the mask that hides it; enter the password itself")
	}
	return nil
}

// ShownProxy is the proxy address as it may be shown, "" for none: a password in it is masked.
func (s Settings) ShownProxy() string {
	u, err := url.Parse(s.Proxy)
	if err != nil {
		return maskedPassword
	}
	if _, ok := u.User.Password(); !ok {
		return s.Proxy
	}
	return u.Redacted()
}
