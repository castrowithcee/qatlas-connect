package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// The question about the own device is asked for each address of a service, one after the other. After a yes
// the service trusts more than before, so the addresses still to ask are read again.

// serverFinding is what stands at one address of a service; name is the address as its provider calls it,
// "" for the base URL.
type serverFinding struct {
	check manage.ServerCheck
	name  string
}

type serverFindings []serverFinding

// main is the finding the note about a failed connection speaks of: one that says what is wrong before one
// that was not read, and that before a trusted one.
func (f serverFindings) main() serverFinding {
	rank := func(s serverFinding) int {
		switch s.check.Finding {
		case provider.CertificateTrusted:
			return 2
		case provider.CertificateUnread:
			return 1
		}
		return 0
	}
	return slices.MinFunc(f, func(a, b serverFinding) int { return rank(a) - rank(b) })
}

// trusts reports whether any address belongs to a service that already trusts certificates.
func (f serverFindings) trusts() bool {
	return slices.ContainsFunc(f, func(s serverFinding) bool { return s.check.Trusts })
}

// deviceRound is one pass over the addresses of the service of a connection, saved or the one draft builds.
type deviceRound struct {
	connection string
	// draft is read anew for every read, since the guided setup keeps each yes in its draft.
	draft     func() *manage.ConnectionDraft
	retry     func(manage.AdminProof) tea.Cmd
	cancelled func()
	// started is set by the first read, which also says whether the service trusted a certificate then.
	started, trusted bool
	// accepted and declined count the answers given so far.
	accepted, declined int
	// proof is the one of the last yes.
	proof manage.AdminProof
}

// addressPurposes are the addresses of a service of provider, the base URL as "", and their names.
func (m *Model) addressPurposes(provider string) ([]string, map[string]string) {
	metadata, _ := m.cfg.ProviderMetadata(provider)
	var purposes []string
	names := map[string]string{}
	if !metadata.NoBaseURL {
		purposes = append(purposes, "")
	}
	for _, a := range metadata.Addresses {
		purposes = append(purposes, a.Purpose)
		names[a.Purpose] = addressName(a)
	}
	return purposes, names
}

// serverProbe returns the read of the given addresses, all of them for none named, to run off the event loop.
func (m *Model) serverProbe(connection string, draft *manage.ConnectionDraft,
	only ...string) func(context.Context) serverFindings {
	service := m.cfg.Connections[connection].Service
	providerID := m.cfg.Services[service].Provider
	if draft != nil {
		providerID = draft.Provider
	}
	purposes, names := m.addressPurposes(providerID)
	if only != nil {
		purposes = only
	}
	svc := m.svc
	return func(ctx context.Context) serverFindings {
		var out serverFindings
		for _, purpose := range purposes {
			check := svc.CheckServerAddress(ctx, connection, draft, purpose)
			// A service without an optional address has nothing to read there.
			if len(names) > 0 && check.Address == "" && check.Finding == provider.CertificateUnread {
				continue
			}
			out = append(out, serverFinding{check, names[purpose]})
		}
		if len(out) == 0 {
			out = serverFindings{{}}
		}
		return out
	}
}

// askDevices opens the question for the first address of found that needs one, and reports whether it did.
func (m *Model) askDevices(round *deviceRound, found serverFindings) bool {
	if !round.started {
		round.started, round.trusted = true, found.trusts()
	}
	var open serverFindings
	for _, f := range found {
		if f.check.Finding == provider.CertificateUnknown {
			open = append(open, f)
		}
	}
	if len(open) == 0 {
		return false
	}
	var rest []string
	for _, f := range open[1:] {
		rest = append(rest, f.check.Purpose)
	}
	asked := m.askDevice(open[0], func(proof manage.AdminProof) tea.Cmd {
		round.accepted++
		round.proof = proof
		return m.nextDevice(round, rest)
	}, func() tea.Cmd {
		round.declined++
		return m.nextDevice(round, rest)
	})
	if asked {
		m.round, m.device.trusted = round, round.trusted
	}
	return asked
}

// nextDevice reads the addresses still to ask, or ends the round.
func (m *Model) nextDevice(round *deviceRound, rest []string) tea.Cmd {
	if len(rest) == 0 {
		return m.endDevices(round)
	}
	var draft *manage.ConnectionDraft
	if round.draft != nil {
		draft = round.draft()
	}
	probe, on := m.serverProbe(round.connection, draft, rest...), m.screen
	return func() tea.Msg { return deviceProbedMsg{round: round, screen: on, found: probe(context.Background())} }
}

// endDevices repeats what failed only where every address asked about was confirmed: a repeat would ask about
// a declined one again.
func (m *Model) endDevices(round *deviceRound) tea.Cmd {
	if round.declined == 0 {
		return round.retry(round.proof)
	}
	said := tDeviceCancelled
	if round.accepted > 0 {
		said = tAddressPartDeclined
	}
	m.say(tr(said))
	round.cancelled()
	return nil
}

// deviceProbedMsg carries the next read of a round back into the event loop.
type deviceProbedMsg struct {
	round  *deviceRound
	screen screen
	found  serverFindings
}

func (msg deviceProbedMsg) apply(m *Model) tea.Cmd {
	if m.round != msg.round || m.screen != msg.screen || m.device != nil || m.testing {
		return nil
	}
	toast, warning := m.toast, m.warning
	if m.askDevices(msg.round, msg.found) {
		return nil
	}
	m.toast, m.warning = toast, warning
	return m.endDevices(msg.round)
}

// deviceAddress is how the question and the notes name the address of f.
func (m *Model) deviceAddress(f serverFinding) string {
	address := m.logText(f.check.Address)
	if f.name == "" {
		return address
	}
	return tr(tAddressNamed, f.name, address)
}
