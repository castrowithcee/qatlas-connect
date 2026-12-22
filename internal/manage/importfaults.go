package manage

import (
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// faultSections maps the sections of a plan whose entries can be faulty to those of the configuration.
var faultSections = map[string]string{
	ImportServices:    config.SectionServices,
	ImportCredentials: config.SectionCredentials,
	ImportConnections: config.SectionConnections,
}

// admitFaults accepts the faults of the entries the plan writes and names them at each entry. A problem the
// target did not have before in an entry outside the plan is returned: an import never breaks one.
func (p *ImportPlan) admitFaults() error {
	if err := newNameClash(p.before, p.cfg); err != nil {
		return err
	}
	writes := map[string]bool{}
	for _, e := range p.Entries {
		if section, ok := faultSections[e.Section]; ok && e.Action != ImportActionSkip {
			writes[section+"."+e.Name] = true
		}
	}
	err := p.cfg.AdmitFaults(func(problem config.Problem) bool {
		return writes[problem.Section+"."+problem.Name] || p.cfg.KnownFault(problem)
	})
	if err != nil {
		return err
	}
	for i, e := range p.Entries {
		if e.Action != ImportActionSkip {
			p.Entries[i].Faults = p.cfg.EntryFaults(faultSections[e.Section], e.Name)
		}
	}
	return nil
}

// Locked returns the connections of the import that a fault locks until it is corrected.
func (r ImportResult) Locked() []string {
	if r.saved == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(r.Connections), func(name string) bool { return !r.saved.Faulty(name) })
}

// approvable returns the connections of the import that ApproveImport may approve: those no fault locks.
func (r ImportResult) approvable() []string {
	return slices.DeleteFunc(slices.Clone(r.Connections), r.saved.Faulty)
}

// Approvable returns the open connections a person can be asked to approve: imported, and locked by no fault.
func (a ImportApproval) Approvable() []ImportOpen {
	var out []ImportOpen
	for _, o := range a.Open {
		if o.Imported && !o.Faulty {
			out = append(out, o)
		}
	}
	return out
}

// approvalsCovering names, sorted, the connections of cfg the unlocked vault v holds an approval for that
// read or forward one of credentials.
func approvalsCovering(cfg *config.Config, v *vault.Vault, credentials []string) ([]string, error) {
	approvals, err := v.Approvals()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, name := range sortedNames(cfg.Connections) {
		if _, ok := approvals[name]; !ok {
			continue
		}
		conn := cfg.Connections[name]
		for _, credential := range credentials {
			if conn.Credential == credential || slices.Contains(conn.ForwardSecrets, credential) {
				names = append(names, name)
				break
			}
		}
	}
	return names, nil
}

// redactErr returns err with its text passed through the service's redaction; errors.Is and errors.As still
// see err.
func (s *Service) redactErr(err error) error {
	if err == nil || s.redactor == nil {
		return err
	}
	return &redactedError{msg: s.redact(err.Error()), err: err}
}

type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }
