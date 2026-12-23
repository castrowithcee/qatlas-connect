package config

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// AddressForm says how an address of a service is spoken to and how the connection gets its TLS. It is the
// scheme the address is written with. Every form is encrypted; there is none without TLS.
type AddressForm string

const (
	AddressHTTPS        AddressForm = "https"
	AddressIMAPS        AddressForm = "imaps"
	AddressIMAPStartTLS AddressForm = "imap+starttls"
	AddressSMTPS        AddressForm = "smtps"
	AddressSMTPStartTLS AddressForm = "smtp+starttls"
)

// AddressForms lists every form.
func AddressForms() []AddressForm {
	return []AddressForm{AddressHTTPS, AddressIMAPS, AddressIMAPStartTLS, AddressSMTPS, AddressSMTPStartTLS}
}

// Port is the standard port of the form, 0 for text that is no form.
func (f AddressForm) Port() int {
	switch f {
	case AddressHTTPS:
		return 443
	case AddressIMAPS:
		return 993
	case AddressIMAPStartTLS:
		return 143
	case AddressSMTPS:
		return 465
	case AddressSMTPStartTLS:
		return 587
	}
	return 0
}

// AddressMetadata declares one address a service of a provider has besides its base URL, or instead of it
// (see ProviderMetadata.NoBaseURL).
//
// Purpose is its stable ID, such as "receive": the key of Service.Addresses and part of every approval, so it
// never changes. Label and Help are what a person reads in English, LabelDE and HelpDE in German.
type AddressMetadata struct {
	Purpose        string
	Label, LabelDE string
	Help, HelpDE   string
	Forms          []AddressFormMetadata
	Optional       bool
}

// AddressFormMetadata is one form an address may have, with the port that counts where the address names none.
// Port 0 stands for the standard port of the form. The first form of an address is the one an editor starts with.
type AddressFormMetadata struct {
	Form AddressForm
	Port int
}

// DefaultPort is the port that counts where an address of the form names none.
func (f AddressFormMetadata) DefaultPort() int {
	if f.Port != 0 {
		return f.Port
	}
	return f.Form.Port()
}

// Address is one address of a service in its parts. Path is there for AddressHTTPS only.
type Address struct {
	Form AddressForm
	Host string
	Port int
	Path string
}

// Addr returns host and port in the form a dialer takes.
func (a Address) Addr() string { return net.JoinHostPort(a.Host, strconv.Itoa(a.Port)) }

// String is the address as Service.Addresses and an approval hold it: form, host in lower case, and port.
func (a Address) String() string { return string(a.Form) + "://" + a.Addr() + a.Path }

// ServiceAddress is one address a service reaches besides its base URL. URL is the text of its Address, with
// the port that counts; for a value the provider does not accept it is the value as written, which never
// reaches a provider (see Config.Faulty) but must not pass for another one in an approval.
type ServiceAddress struct {
	Purpose string
	URL     string
}

const maxAddressLength = 2048

// addressHost is a host name; an IP address is checked as one.
var addressHost = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_-]*[A-Za-z0-9_])?(\.[A-Za-z0-9_]([A-Za-z0-9_-]*[A-Za-z0-9_])?)*\.?$`)

// ParseAddress reads an address of a service. A missing port is that of the form in forms, which also are the
// forms allowed. An error names the rule and never the value, which may hold a pasted secret.
func ParseAddress(raw string, forms []AddressFormMetadata) (Address, error) {
	if raw == "" {
		return Address{}, errors.New("must not be empty")
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > maxAddressLength {
		return Address{}, errors.New("is not a valid address; " + addressRule(forms))
	}
	at := slices.IndexFunc(forms, func(f AddressFormMetadata) bool { return string(f.Form) == u.Scheme })
	switch {
	case at < 0 || AddressForm(u.Scheme).Port() == 0:
		return Address{}, errors.New("does not use an accepted form; " + addressRule(forms))
	case u.User != nil || strings.ContainsAny(raw, "?#"):
		return Address{}, errors.New("must hold no user name, password, query or fragment; " + addressRule(forms))
	case !validAddressHost(u):
		return Address{}, errors.New("must name a server by its host name or IP address; " + addressRule(forms))
	case u.Path != "" && forms[at].Form != AddressHTTPS:
		return Address{}, errors.New("must end after the port; " + addressRule(forms))
	}
	port, ok := portOf(u, forms[at].DefaultPort())
	if !ok {
		return Address{}, errors.New("must use a port from 1 to 65535")
	}
	address := Address{Form: forms[at].Form, Host: strings.ToLower(u.Hostname()), Port: port, Path: u.EscapedPath()}
	// Escaping can make the path longer than it was written, and the text must be readable again.
	if len(address.String()) > maxAddressLength {
		return Address{}, errors.New("is too long")
	}
	return address, nil
}

func portOf(u *url.URL, standard int) (int, bool) {
	if u.Port() == "" {
		return standard, true
	}
	port, err := strconv.Atoi(u.Port())
	return port, err == nil && port >= 1 && port <= 65535
}

func validAddressHost(u *url.URL) bool {
	host := u.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == "" && !strings.HasSuffix(u.Host, ":")
	}
	return len(host) <= 253 && addressHost.MatchString(host) && !strings.HasSuffix(u.Host, ":")
}

func addressRule(forms []AddressFormMetadata) string {
	texts := make([]string, len(forms))
	for i, f := range forms {
		texts[i] = string(f.Form) + "://HOST:PORT"
	}
	return "write it as " + strings.Join(texts, " or ")
}

// anyForm are all forms with their standard ports.
func anyForm() []AddressFormMetadata {
	var forms []AddressFormMetadata
	for _, form := range AddressForms() {
		forms = append(forms, AddressFormMetadata{Form: form})
	}
	return forms
}

// MaskAddress returns an address of a service as it may be shown. One that is no address may hold anything and
// is masked whole.
func MaskAddress(raw string) string {
	if _, err := ParseAddress(raw, anyForm()); err != nil {
		return SecretMask
	}
	return raw
}

// AddressOf returns the declaration of the address with that purpose.
func (m ProviderMetadata) AddressOf(purpose string) (AddressMetadata, bool) {
	for _, address := range m.Addresses {
		if address.Purpose == purpose {
			return address, true
		}
	}
	return AddressMetadata{}, false
}

// ServiceAddresses returns the addresses a service reaches besides its base URL, sorted by purpose. Every key
// of the service is among them. One its provider does not declare may be a pasted secret, so a digest stands for
// it; its service is faulty.
func (c *Config) ServiceAddresses(s Service) []ServiceAddress {
	metadata, _ := c.providerCatalog().ProviderMetadata(s.Provider)
	var out []ServiceAddress
	for _, purpose := range sortedKeys(s.Addresses) {
		address := ServiceAddress{Purpose: purpose, URL: s.Addresses[purpose]}
		if declared, ok := metadata.AddressOf(purpose); ok {
			if parsed, err := ParseAddress(address.URL, declared.Forms); err == nil {
				address.URL = parsed.String()
			}
		} else {
			address.Purpose = fmt.Sprintf("unknown-%x", sha256.Sum256([]byte(purpose)))[:16]
		}
		out = append(out, address)
	}
	return out
}

// Address returns the address of the connection's service with that purpose; false for one it does not have.
func (r *Resolved) Address(purpose string) (Address, bool) {
	for _, address := range r.Addresses {
		if address.Purpose == purpose {
			parsed, err := ParseAddress(address.URL, anyForm())
			return parsed, err == nil
		}
	}
	return Address{}, false
}

// validateAddresses checks the addresses of service name against what its provider declares. No text of it
// quotes a value or a key the provider does not declare: either may hold a pasted secret.
func (s Service) validateAddresses(name string, metadata ProviderMetadata, report func(Problem)) {
	if len(metadata.Addresses) == 0 {
		if len(s.Addresses) > 0 {
			report(problem(SectionServices, name, "addresses", CodeAddressesUnsupported,
				"must be absent: the provider has no addresses besides its base URL"))
		}
		return
	}
	var purposes []string
	for _, declared := range metadata.Addresses {
		purposes = append(purposes, declared.Purpose)
		raw, set := s.Addresses[declared.Purpose]
		if !set {
			if !declared.Optional {
				report(problem(SectionServices, name, "addresses."+declared.Purpose, CodeAddressMissing,
					"is required; %s", addressRule(declared.Forms)))
			}
			continue
		}
		if _, err := ParseAddress(raw, declared.Forms); err != nil {
			report(problem(SectionServices, name, "addresses."+declared.Purpose, CodeInvalidAddress, "%v", err))
		}
	}
	for purpose := range s.Addresses {
		if !slices.Contains(purposes, purpose) {
			report(problem(SectionServices, name, "addresses", CodeUnknownAddress,
				"hold an address the provider does not have; it has %s", strings.Join(purposes, ", ")).
				with("purposes", strings.Join(purposes, ", ")))
			return
		}
	}
}

// ValidateAddresses checks the declaration of the provider's addresses.
func (m ProviderMetadata) ValidateAddresses() error {
	required := false
	for i, a := range m.Addresses {
		if err := a.validate(); err != nil {
			return fmt.Errorf("address %q %w", a.Purpose, err)
		}
		if slices.ContainsFunc(m.Addresses[:i], func(o AddressMetadata) bool { return o.Purpose == a.Purpose }) {
			return fmt.Errorf("address %q is declared twice", a.Purpose)
		}
		required = required || !a.Optional
	}
	if m.NoBaseURL && (!required || m.DefaultBaseURL != "" || m.ValidateBaseURL != nil) {
		return errors.New("a provider without a base URL needs a required address and declares nothing about a base URL")
	}
	return nil
}

func (a AddressMetadata) validate() error {
	if validateName(a.Purpose) != nil {
		return errors.New("needs a purpose that follows the naming rule")
	}
	if a.Label == "" || a.LabelDE == "" || a.Help == "" || a.HelpDE == "" {
		return errors.New("needs its label and help in English and German")
	}
	if len(a.Forms) == 0 {
		return errors.New("accepts no form")
	}
	for i, f := range a.Forms {
		if f.Form.Port() == 0 || f.Port < 0 || f.Port > 65535 ||
			slices.ContainsFunc(a.Forms[:i], func(o AddressFormMetadata) bool { return o.Form == f.Form }) {
			return errors.New("has an unknown or repeated form, or no valid port")
		}
	}
	return nil
}

// AddressesFor returns a copy of the addresses of s for the same service of provider: none for another one, which
// has other addresses.
func (s Service) AddressesFor(provider string) map[string]string {
	if s.Provider != provider {
		return nil
	}
	return cloneStrings(s.Addresses)
}
