package tui

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The rows of the addresses of a service: server name, port and encryption for each address its provider
// declares. The person types the parts, the core composes and checks the address (manage.ComposeAddress).

// labelSep ends the drawn part of a row label; what follows keeps the label of an address row unique.
const labelSep = "\x1f"

// drawnLabel is the part of a row label that the catalog translates.
func drawnLabel(label string) string {
	shown, _, _ := strings.Cut(label, labelSep)
	return shown
}

const (
	addrHost = "host"
	addrPort = "port"
	addrForm = "encryption"
)

// addressRow says which part of which address a row holds.
type addressRow struct {
	purpose, part string
	forms         []config.AddressFormMetadata
}

// addressName is how the address is called in the language of the editor.
func addressName(a config.AddressMetadata) string {
	if uiLang == i18n.German {
		return a.LabelDE
	}
	return a.Label
}

func addressHelp(a config.AddressMetadata) string {
	if uiLang == i18n.German {
		return a.HelpDE
	}
	return a.Help
}

func defaultPort(forms []config.AddressFormMetadata, form string) string {
	for _, f := range forms {
		if string(f.Form) == form {
			return strconv.Itoa(f.DefaultPort())
		}
	}
	return ""
}

// addressFields are the rows of the addresses of provider, filled from stored. A stored value that is no
// address is never shown; the mask stands for it, which is refused until the person replaces or clears it.
func (m *Model) addressFields(provider string, stored map[string]string) []field {
	metadata, _ := m.cfg.ProviderMetadata(provider)
	var out []field
	for _, a := range metadata.Addresses {
		if len(a.Forms) == 0 {
			continue
		}
		input := manage.AddressInput{Form: a.Forms[0].Form, Port: strconv.Itoa(a.Forms[0].DefaultPort())}
		if raw := stored[a.Purpose]; raw != "" {
			if split, ok := manage.SplitAddress(raw, a); ok {
				input = split
			} else {
				input.Host = config.SecretMask
			}
		}
		row := func(part, label string) field {
			f := textField(label+labelSep+a.Purpose+labelSep+part, "", false)
			f.addr = &addressRow{purpose: a.Purpose, part: part, forms: a.Forms}
			return f
		}
		host := row(addrHost, addressName(a)).withHint(addressHelp(a))
		host.text = input.Host
		port := row(addrPort, addrPort).withHint(tr(tAddressPortHint)).withDetail(tr(tAddressPortDetail))
		port.text = input.Port
		form := row(addrForm, addrForm).withHint(tr(tAddressFormHint)).withDetail(tr(tAddressFormDetail))
		form.kind = fieldChoice
		for i, f := range a.Forms {
			form.choices = append(form.choices, string(f.Form))
			if f.Form == input.Form {
				form.index = i
			}
		}
		form.hidden = len(a.Forms) < 2
		out = append(out, host, port, form)
	}
	return out
}

// hasBaseURL reports whether a service of provider has a base URL.
func (m *Model) hasBaseURL(provider string) bool {
	metadata, _ := m.cfg.ProviderMetadata(provider)
	return !metadata.NoBaseURL
}

// syncAddressRows hides the rows that stay hidden whatever else shows the rows of a form: the base URL of a
// provider without one and the choice of an address with one form.
func (m *Model) syncAddressRows(provider string) {
	for i := range m.fields {
		f := &m.fields[i]
		switch {
		case f.addr != nil && f.addr.part == addrForm && len(f.choices) < 2:
			f.hidden = true
		case f.label == "base url" && !m.hasBaseURL(provider):
			f.hidden = true
		}
	}
}

// rebuildAddressRows replaces the address rows of the service form by those of the chosen provider, which
// drops what was typed for another one.
func (m *Model) rebuildAddressRows() {
	provider := m.fieldValue(providerLabel)
	m.fields = slices.DeleteFunc(m.fields, func(f field) bool { return f.addr != nil })
	at := slices.IndexFunc(m.fields, func(f field) bool { return f.label == "base url" })
	if at < 0 {
		return
	}
	m.fields[at].hidden = false
	rows := m.addressFields(provider, m.cfg.Services[m.formSource()].AddressesFor(provider))
	m.fields = slices.Insert(m.fields, at+1, rows...)
	if !m.hasBaseURL(provider) {
		m.fields[at].text, m.fields[at].hidden = "", true
	}
}

// addressFormChosen moves the port to the default of the newly chosen form, unless the person changed it.
func (m *Model) addressFormChosen(previous string) {
	chosen := m.fields[m.focus]
	for i := range m.fields {
		f := &m.fields[i]
		if f.addr == nil || f.addr.part != addrPort || f.addr.purpose != chosen.addr.purpose {
			continue
		}
		if f.text == "" || f.text == defaultPort(f.addr.forms, previous) {
			f.text = defaultPort(f.addr.forms, chosen.value())
		}
	}
}

// Problem codes of the editor for what the core never gets to see (see manage.ComposeAddress).
var addressInputCodes = map[error]string{
	manage.ErrAddressHostIsURL:   "address-host-is-url",
	manage.ErrAddressHostHasPort: "address-host-has-port",
	manage.ErrAddressHostHasPath: "address-host-has-path",
	manage.ErrAddressPort:        "address-port",
}

var addressTexts = map[string]textID{
	config.CodeAddressMissing: tAddressMissing,
	config.CodeInvalidAddress: tAddressInvalid,
	"address-host-is-url":     tAddressHostIsURL,
	"address-host-has-port":   tAddressHostHasPort,
	"address-host-has-path":   tAddressHostHasPath,
	"address-port":            tAddressPortInvalid,
}

// composeAddresses is the addresses the rows of page hold, by purpose, and what is refused about them for the
// service name. An address without a server name is left out.
func composeAddresses(page []field, name string) (map[string]string, error) {
	inputs := map[string]*manage.AddressInput{}
	var purposes []string
	for _, f := range page {
		if f.addr == nil {
			continue
		}
		in := inputs[f.addr.purpose]
		if in == nil {
			in = &manage.AddressInput{}
			inputs[f.addr.purpose] = in
			purposes = append(purposes, f.addr.purpose)
		}
		switch f.addr.part {
		case addrHost:
			in.Host = f.value()
		case addrPort:
			in.Port = f.value()
		default:
			in.Form = config.AddressForm(f.value())
		}
	}
	var out map[string]string
	var problems []error
	for _, purpose := range purposes {
		address, err := manage.ComposeAddress(*inputs[purpose])
		if err != nil {
			field := "addresses." + purpose
			if errors.Is(err, manage.ErrAddressPort) {
				field += "." + addrPort
			}
			problems = append(problems, config.Problem{Section: config.SectionServices, Name: name, Field: field,
				Code: addressInputCodes[err]})
			continue
		}
		if address == "" {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[purpose] = address
	}
	return out, errors.Join(problems...)
}

// formAddresses is what the service form stores as addresses of a service of provider. A provider without
// addresses has no rows, so the form keeps those of the entry it started from.
func (m *Model) formAddresses(provider, name string, kept config.Service) (map[string]string, error) {
	if metadata, _ := m.cfg.ProviderMetadata(provider); len(metadata.Addresses) == 0 {
		return kept.AddressesFor(provider), nil
	}
	return composeAddresses(m.fields, name)
}

// addressRowLabel is the label of the open form's row for the field of a problem, such as "addresses.send" or
// "addresses.send.port"; "" for none.
func (m *Model) addressRowLabel(field string) string {
	purpose, ok := strings.CutPrefix(field, "addresses.")
	if !ok {
		return ""
	}
	part := addrHost
	if rest, isPort := strings.CutSuffix(purpose, "."+addrPort); isPort {
		purpose, part = rest, addrPort
	}
	for _, f := range m.fields {
		if f.addr != nil && f.addr.purpose == purpose && f.addr.part == part {
			return f.label
		}
	}
	return ""
}

// addressText is one address of a service as the lists and summaries name it.
type addressText struct{ name, text string }

// serviceAddressTexts are the addresses of s in the order its provider declares them, each with its server,
// port and encryption. A value that is no address is masked.
func (m *Model) serviceAddressTexts(cfg *config.Config, s config.Service) []addressText {
	metadata, _ := cfg.ProviderMetadata(s.Provider)
	var out []addressText
	for _, a := range metadata.Addresses {
		raw, set := s.Addresses[a.Purpose]
		if !set {
			continue
		}
		text := config.SecretMask
		if address, err := config.ParseAddress(raw, a.Forms); err == nil {
			text = m.safeText(address.Addr()+address.Path) + " · " + valueText(addrForm, string(address.Form))
		}
		out = append(out, addressText{addressName(a), text})
	}
	return out
}

// serviceWhere is where a service of cfg is reached, in one line and never cut, since the end of a host decides:
// its base URL, then every address.
func (m *Model) serviceWhere(cfg *config.Config, s config.Service) string {
	var parts []string
	if s.BaseURL != "" {
		parts = append(parts, m.safeText(config.MaskURL(s.BaseURL)))
	}
	for _, a := range m.serviceAddressTexts(cfg, s) {
		parts = append(parts, tr(tAddressSummaryOfName, a.name, a.text))
	}
	return strings.Join(parts, ", ")
}

// whereFacts are the facts about where a service is reached: its base URL, or each of its addresses.
func (m *Model) whereFacts(svc config.Service) []detailFact {
	var facts []detailFact
	for _, a := range m.serviceAddressTexts(m.cfg, svc) {
		facts = append(facts, detailFact{a.name, a.text})
	}
	if svc.BaseURL != "" || len(facts) == 0 {
		facts = slices.Insert(facts, 0, detailFact{"Base URL", config.MaskURL(svc.BaseURL)})
	}
	return facts
}

// fieldRow is the label of the row that edits field of an entry of section.
func (m *Model) fieldRow(section, field string) string {
	if section == config.SectionServices && strings.HasPrefix(field, "addresses.") {
		return m.addressRowLabel(field)
	}
	return problemRows[section][field]
}

// serviceRows completes the rows of the service form for what its provider declares: the base URL, preset for
// a fresh entry, and the addresses behind it.
func (m *Model) serviceRows(fields []field, s config.Service, fresh bool) []field {
	provider := fields[1].value()
	if fresh {
		metadata, _ := m.cfg.ProviderMetadata(provider)
		fields[2].text = metadata.DefaultBaseURL
	}
	fields[2].hidden = !m.hasBaseURL(provider)
	return slices.Insert(fields, 3, m.addressFields(provider, s.AddressesFor(provider))...)
}

// draftAddresses is the addresses of the service page of the guided setup. What cannot be composed is refused
// by setupCandidate before a draft is used.
func draftAddresses(page []field) map[string]string {
	addresses, _ := composeAddresses(page, "")
	return addresses
}

// secretGoesTo is the line of the connection form and of the guided setup that names every address the chosen
// service sends the secret to, "" where there is none. Saving may approve the connection and the target choice
// reads the secret, so it is made from the loaded configuration each time the form is brought in line.
func (m *Model) secretGoesTo() string {
	name := ""
	switch {
	case m.wizard != nil && m.wizard.step == stepService:
		name = m.fieldValue(serviceLabel)
	case m.wizard != nil && m.wizard.step > stepService:
		name = pageValue(m.wizard.pages[stepService], serviceLabel)
	case m.wizard == nil && m.section == sectionConnections:
		name = m.fieldValue(serviceLabel)
	}
	service, ok := m.cfg.Services[name]
	if !ok {
		return ""
	}
	service.BaseURL = m.cfg.ServiceBaseURL(service)
	return tr(tAddressSecretGoes, name, m.serviceWhere(m.cfg, service))
}

// kitRecipientID and kitRecipientFirstID are the IDs of the fields that name the recipient of the secret; no
// row has an ID like them.
const (
	kitRecipientID      = kitRowPrefix + "recipient"
	kitRecipientFirstID = kitRowPrefix + "recipient first"
)

// addRecipientField puts where the secret goes behind the service row, and at the end of the first section where
// the service row stands in another one or the form has none: a wide form opens on its first section and shows
// only that. It is no row, so it is never edited, saved or counted as a change.
func (m *Model) addRecipientField(spec *kittui.FormSpec) {
	where := m.secretGoesTo()
	if where == "" || len(spec.Fields) == 0 {
		return
	}
	insert := func(at int, id kittui.FieldID) {
		spec.Fields = slices.Insert(spec.Fields, at+1, kittui.FormField{ID: id, Section: spec.Fields[at].Section,
			Label: tAddressSecretLabel, Kind: kittui.FieldReadOnly, Value: kittui.FormValue{Text: m.safeText(where)}})
	}
	// The first section, never the advanced one, which may stay closed.
	first := spec.Fields[max(slices.IndexFunc(spec.Fields, func(f kittui.FormField) bool {
		return f.Section != kittui.SectionID(secAdvanced)
	}), 0)].Section
	end := 0
	for i, f := range spec.Fields {
		if f.Section == first {
			end = i
		}
	}
	at := slices.IndexFunc(spec.Fields, func(f kittui.FormField) bool { return f.ID == serviceLabel })
	if at >= 0 {
		elsewhere := spec.Fields[at].Section != first
		insert(at, kitRecipientID)
		if !elsewhere {
			return
		}
		if at < end {
			end++
		}
	}
	insert(end, kitRecipientFirstID)
}
