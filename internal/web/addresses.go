package web

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The addresses of a service: server name, port and encryption for each address its provider declares. The
// person types the parts, the core composes and checks them (manage.ComposeAddress).

// addressValues is one address as the form carries it. Shown is the encryption the port was filled for, so
// that a port left at its default follows a newly chosen encryption without a script.
type addressValues struct{ Host, Port, Form, Shown string }

const (
	addrHostField  = "addr_host_"
	addrPortField  = "addr_port_"
	addrFormField  = "addr_form_"
	addrShownField = "addr_shown_"
)

// parseAddressFields reads the address fields of a new service. With an existing service they are dropped,
// never shown again.
func parseAddressFields(v url.Values) map[string]addressValues {
	if service := v.Get("service"); service != "" && service != newServiceChoice {
		return nil
	}
	out := map[string]addressValues{}
	for key := range v {
		if purpose, ok := strings.CutPrefix(key, addrHostField); ok {
			out[purpose] = addressValues{Host: v.Get(key), Port: v.Get(addrPortField + purpose),
				Form: v.Get(addrFormField + purpose), Shown: v.Get(addrShownField + purpose)}
		}
	}
	return out
}

// encryptionText is how a person reads a form of an address.
func encryptionText(form config.AddressForm) string {
	if strings.HasSuffix(string(form), "+starttls") {
		return "Encrypted after STARTTLS (required)"
	}
	return "Encrypted from the start of the connection (TLS)"
}

func formMetadata(a config.AddressMetadata, form string) (config.AddressFormMetadata, bool) {
	for _, f := range a.Forms {
		if string(f.Form) == form {
			return f, true
		}
	}
	return config.AddressFormMetadata{}, false
}

// filledAddress completes what the form holds for a: the encryption, and the port that goes with it.
func filledAddress(a config.AddressMetadata, in addressValues) addressValues {
	if len(a.Forms) == 0 {
		return in
	}
	if in.Form == "" {
		in.Form = string(a.Forms[0].Form)
	}
	chosen, known := formMetadata(a, in.Form)
	former, moved := formMetadata(a, in.Shown)
	if known && (strings.TrimSpace(in.Port) == "" ||
		(moved && in.Shown != in.Form && in.Port == strconv.Itoa(former.DefaultPort()))) {
		in.Port = strconv.Itoa(chosen.DefaultPort())
	}
	in.Shown = in.Form
	return in
}

var addressInputTexts = map[error]string{
	manage.ErrAddressHostIsURL:   "enter only the server name, without a scheme such as the one before ://",
	manage.ErrAddressHostHasPort: "enter the port in the port field, not after the server name",
	manage.ErrAddressHostHasPath: "enter only the server name, without anything after it",
	manage.ErrAddressForm:        "choose one of the encryptions offered",
	manage.ErrAddressPort:        "the port is a number from 1 to 65535",
}

// composeFormAddresses is the addresses the form holds for its provider, by purpose. It completes f in place
// and drops a refused server name or port from it, which may hold a pasted secret and is not shown again.
func composeFormAddresses(cfg *config.Config, f connectionForm) (map[string]string, error) {
	metadata, _ := cfg.ProviderMetadata(f.Provider)
	var out map[string]string
	var problems []error
	for _, a := range metadata.Addresses {
		in := filledAddress(a, f.Addresses[a.Purpose])
		address, err := composeFormAddress(a, in)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", a.Label, err))
		}
		// Each part is judged on its own: the first error must not keep the other one, which may hold a secret.
		if !validPort(in.Port) {
			in.Port = ""
		}
		if _, hostErr := composeFormAddress(a, addressValues{Host: in.Host, Form: in.Form}); hostErr != nil {
			in.Host = ""
		}
		if f.Addresses != nil {
			f.Addresses[a.Purpose] = in
		}
		if address != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[a.Purpose] = address
		}
	}
	return out, errors.Join(problems...)
}

func validPort(port string) bool {
	port = strings.TrimSpace(port)
	n, err := strconv.Atoi(port)
	return port == "" || err == nil && n >= 1 && n <= 65535
}

// draftAddresses is the addresses of a new service for a draft, leaving f as it is: buildConnectionCandidate
// reports what is refused.
func draftAddresses(cfg *config.Config, f connectionForm) map[string]string {
	f.Addresses = maps.Clone(f.Addresses)
	addresses, _ := composeFormAddresses(cfg, f)
	return addresses
}

// composeFormAddress is one address as a configuration stores it, "" for an optional one left empty.
func composeFormAddress(a config.AddressMetadata, in addressValues) (string, error) {
	address, err := manage.ComposeAddress(manage.AddressInput{Form: config.AddressForm(in.Form), Host: in.Host, Port: in.Port})
	if err != nil {
		return "", &addressInputError{text: addressInputTexts[err], cause: err}
	}
	if address == "" {
		if a.Optional {
			return "", nil
		}
		return "", errors.New("enter the server name")
	}
	if _, err := config.ParseAddress(address, a.Forms); err != nil {
		return "", errors.New("this is not a server name. Enter only the name or IP address, without user name or other additions")
	}
	return address, nil
}

type addressInputError struct {
	text  string
	cause error
}

func (e *addressInputError) Error() string { return e.text }
func (e *addressInputError) Unwrap() error { return e.cause }

// ServiceWhere lists where a service is reached: its base URL, then each address its provider declares with
// its server, port and encryption. A value that is no address is masked.
func ServiceWhere(cfg *config.Config, s config.Service) []string {
	metadata, _ := cfg.ProviderMetadata(s.Provider)
	var out []string
	if !metadata.NoBaseURL || s.BaseURL != "" {
		out = append(out, config.MaskURL(cfg.ServiceBaseURL(s)))
	}
	for _, a := range metadata.Addresses {
		raw, set := s.Addresses[a.Purpose]
		if !set {
			continue
		}
		text := config.SecretMask
		if address, err := config.ParseAddress(raw, a.Forms); err == nil {
			text = address.Addr() + address.Path + " · " + encryptionText(address.Form)
		}
		out = append(out, a.Label+": "+text)
	}
	return out
}

// serviceFields is what the build page shows about services: the fields of a new one and where each existing
// one sends the secret.
type serviceFields struct {
	BaseURL   bool
	Addresses []addressField
	Existing  []summaryRow
}

type addressField struct {
	Purpose, Label, Help, Host, Port string
	Forms                            []encryptionRow
}

type encryptionRow struct {
	optionRow
	// Default is the port the encryption comes with, for the script that moves the port along.
	Default int
}

func serviceFieldsOf(cfg *config.Config, f connectionForm) serviceFields {
	metadata, _ := cfg.ProviderMetadata(f.Provider)
	out := serviceFields{BaseURL: !metadata.NoBaseURL}
	for _, a := range metadata.Addresses {
		in := filledAddress(a, f.Addresses[a.Purpose])
		row := addressField{Purpose: a.Purpose, Label: a.Label, Help: a.Help, Host: in.Host, Port: in.Port}
		for _, form := range a.Forms {
			row.Forms = append(row.Forms, encryptionRow{optionRow{Value: string(form.Form),
				Label: encryptionText(form.Form), Selected: string(form.Form) == in.Form}, form.DefaultPort()})
		}
		out.Addresses = append(out.Addresses, row)
	}
	for _, name := range manage.ProviderServices(cfg, f.Provider) {
		out.Existing = append(out.Existing, summaryRow{name, strings.Join(ServiceWhere(cfg, cfg.Services[name]), ", ")})
	}
	return out
}

const addressTemplates = `
{{define "service-fields"}}
{{if .Existing}}<ul class="hint">
{{range .Existing}}<li>{{.Label}}: your secret goes to {{.Value}}</li>
{{end}}</ul>{{end}}
{{end}}

{{define "new-address-fields"}}
{{range .Addresses}}
<fieldset class="field">
<legend>{{.Label}} of a new service</legend>
<div class="field">
<label for="addr-host-{{.Purpose}}">Server name</label>
<input id="addr-host-{{.Purpose}}" type="text" name="addr_host_{{.Purpose}}" value="{{.Host}}" autocomplete="off">
<p class="hint">{{.Help}}</p>
</div>
<div class="field">
<label for="addr-port-{{.Purpose}}">Port</label>
<input id="addr-port-{{.Purpose}}" type="text" inputmode="numeric" name="addr_port_{{.Purpose}}" value="{{.Port}}" autocomplete="off">
<p class="hint">The port your provider names. It starts with the usual one for the encryption.</p>
</div>
{{$purpose := .Purpose}}{{if gt (len .Forms) 1}}<div class="field">
<label for="addr-form-{{.Purpose}}">Encryption</label>
<select id="addr-form-{{.Purpose}}" name="addr_form_{{.Purpose}}">
{{range .Forms}}<option value="{{.Value}}" data-port="{{.Default}}"{{if .Selected}} selected{{end}}>{{.Label}}</option>
{{end}}</select>
</div>{{else}}{{range .Forms}}<p class="hint">{{.Label}}</p>
<input type="hidden" name="addr_form_{{$purpose}}" value="{{.Value}}">{{end}}{{end}}
{{range .Forms}}{{if .Selected}}<input type="hidden" name="addr_shown_{{$purpose}}" value="{{.Value}}">{{end}}{{end}}
</fieldset>
{{end}}
{{if .Addresses}}<script src="{{path "/static/js/address-port.js"}}" defer></script>{{end}}
{{end}}

{{define "address-hidden"}}
{{range $p, $a := .}}<input type="hidden" name="addr_host_{{$p}}" value="{{$a.Host}}">
<input type="hidden" name="addr_port_{{$p}}" value="{{$a.Port}}">
<input type="hidden" name="addr_form_{{$p}}" value="{{$a.Form}}">
<input type="hidden" name="addr_shown_{{$p}}" value="{{$a.Shown}}">
{{end}}
{{end}}
`
