package config

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// faults is what a configuration knows about its faulty entries. Both maps are replaced and never changed, so
// copies of a configuration share them.
type faults struct {
	// known are the faults the configuration may be saved with, see faultKeys.
	known map[string]bool
	// connections are the faults that lock each connection: its own and those of the entries it uses.
	connections map[string][]Problem
	// entries are the faults of each entry itself, by "section.name".
	entries map[string][]Problem
}

// notAFault lists the problems of an entry that refuse the whole configuration instead of locking the entry:
// its identity or a reference is unclear, the value is most likely a pasted secret, or the next save would
// drop the value and with it the fault.
var notAFault = map[string]bool{
	CodeInvalidName: true, CodeInvalidID: true, CodeDuplicateID: true,
	CodeUnknownService: true, CodeUnknownCredential: true, CodeUnknownForwardSecret: true,
	CodeSecretValuesNotAllowed: true, CodeInvalidEnvName: true, CodeEmptySecretRole: true,
	CodePathsEmpty: true, CodeFilesEmpty: true, CodePermissionsAndEffects: true, CodePermissionsRenamed: true,
}

// lockless lists the faults that do not lock their connection by themselves: outdated targets lock by their own
// mark, and a temporary tool without a readable end only offers nothing.
var lockless = map[string]bool{CodeTargetsOutdated: true, CodeInvalidTemporaryEnd: true}

// IsFault reports whether the problem concerns the content of one service, credential or connection, so that
// the entry can be kept as it is while the connections that use it stay locked.
func (p Problem) IsFault() bool {
	switch p.Section {
	case SectionServices, SectionCredentials, SectionConnections:
		return p.Name != "" && !notAFault[p.Code]
	}
	return false
}

// AdmitFaults validates c and accepts the faults admit answers true for, nil accepting every one. An accepted
// fault locks the connections it concerns (see ConnectionFaults) and can be saved. Any other problem is
// returned, with a nil admit together with the faults so a reader of the file sees all of them at once, and c
// stays as it was.
func (c *Config) AdmitFaults(admit func(Problem) bool) error {
	all := c.Validate()
	problems := Problems(all)
	next := faults{known: map[string]bool{}, connections: map[string][]Problem{}, entries: map[string][]Problem{}}
	var refused []error
	for _, p := range problems {
		if !p.IsFault() || admit != nil && !admit(p) {
			refused = append(refused, p)
			continue
		}
		for _, key := range c.faultKeys(p) {
			next.known[key] = true
		}
		next.entries[p.Section+"."+p.Name] = append(next.entries[p.Section+"."+p.Name], p)
	}
	if len(refused) > 0 && admit == nil {
		return all
	}
	if len(refused) > 0 {
		return errors.Join(refused...)
	}
	for name, conn := range c.Connections {
		for _, p := range problems {
			if !lockless[p.Code] && conn.concernedBy(name, p) {
				next.connections[name] = append(next.connections[name], p)
			}
		}
	}
	c.faults = next
	return nil
}

// DecodeSound is Decode for a configuration that must hold no fault either, such as the document of a test.
func DecodeSound(r io.Reader, providers ...ProviderCatalog) (*Config, error) {
	cfg, err := Decode(r, providers...)
	if err == nil {
		err = cfg.Validate()
	}
	return cfg, err
}

// concernedBy reports whether p is a problem of the connection called name or of an entry it uses.
func (c Connection) concernedBy(name string, p Problem) bool {
	switch p.Section {
	case SectionConnections:
		return p.Name == name
	case SectionServices:
		return p.Name == c.Service
	case SectionCredentials:
		return p.Name == c.Credential || slices.Contains(c.ForwardSecrets, p.Name)
	}
	return false
}

// faultKeys name a fault by its entry, field and rule, without the position, so it stays the same one while
// other values of the field change. The entry counts by its name and by its id, which a rename keeps.
func (c *Config) faultKeys(p Problem) []string {
	id := ""
	switch p.Section {
	case SectionServices:
		id = c.Services[p.Name].ID
	case SectionCredentials:
		id = c.Credentials[p.Name].ID
	case SectionConnections:
		id = c.Connections[p.Name].ID
	}
	rule := "\x00" + p.Field + "\x00" + p.Code
	keys := []string{p.Section + "\x00name\x00" + p.Name + rule}
	if id != "" {
		keys = append(keys, p.Section+"\x00id\x00"+id+rule)
	}
	return keys
}

// KnownFault reports whether c was loaded, imported or last saved with the fault p. Outdated targets always
// count: their mark in the file is what locks the connection.
func (c *Config) KnownFault(p Problem) bool {
	if p.Code == CodeTargetsOutdated {
		return true
	}
	for _, key := range c.faultKeys(p) {
		if c.faults.known[key] {
			return true
		}
	}
	return false
}

// ValidateChange is Validate for a change to a loaded configuration: it leaves out the faults the
// configuration had before, so a faulty entry blocks no other change, and reports every new problem.
func (c *Config) ValidateChange() error {
	var found []error
	for _, p := range Problems(c.Validate()) {
		if !p.IsFault() || !c.KnownFault(p) {
			found = append(found, p)
		}
	}
	return errors.Join(found...)
}

// Faulty reports whether a fault locks the named connection, as of the last load or save.
func (c *Config) Faulty(name string) bool { return len(c.faults.connections[name]) > 0 }

// ConnectionFaults returns the faults that lock the named connection: its own, and those of its service, its
// credential and its forward credentials. Outdated targets are no part of them; they lock by their own mark.
func (c *Config) ConnectionFaults(name string) []Problem { return c.faults.connections[name] }

// EntryFaults returns the faults of one service, credential or connection itself, outdated targets included,
// as of the last load or save.
func (c *Config) EntryFaults(section, name string) []Problem {
	return c.faults.entries[section+"."+name]
}

// FaultText words problems for a person, each with its advice. It may quote a value of the configuration.
func FaultText(problems []Problem) string {
	texts := make([]string, len(problems))
	for i, p := range problems {
		texts[i] = p.Error()
		if hint := p.Hint(); hint != "" {
			texts[i] += " - " + hint
		}
	}
	return strings.Join(texts, "; ")
}

// CopyFaults lets c, which holds entries of from, be saved with the faults from may be saved with.
func (c *Config) CopyFaults(from *Config) { c.faults.known = from.faults.known }

// LocksConnection reports whether the refusal concerns the connection as a whole rather than one tool.
func LocksConnection(reason Refusal) bool {
	return reason == RefusalDisabled || reason == RefusalTargetsOutdated || reason == RefusalInvalid
}

// FaultyConnectionError reports a connection that is locked because of a faulty entry.
type FaultyConnectionError struct {
	Name     string
	Problems []Problem
}

// Unwrap makes the error count as an invalid configuration wherever errors are classified.
func (e *FaultyConnectionError) Unwrap() error {
	return &InvalidError{Err: errors.Join(asErrors(e.Problems)...)}
}

func asErrors(problems []Problem) []error {
	out := make([]error, len(problems))
	for i, p := range problems {
		out[i] = p
	}
	return out
}

func (e *FaultyConnectionError) Error() string {
	return fmt.Sprintf("connection %q is locked until its configuration is corrected: %s", e.Name,
		FaultText(e.Problems))
}
