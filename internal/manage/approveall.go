package manage

import (
	"context"
	"errors"
	"reflect"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// ErrOpenApprovalsMoved says that the open approvals are no longer those a person agreed to.
var ErrOpenApprovalsMoved = errors.New("the open approvals changed after the question")

// OpenApprovals is what a question about approving everything shows and what a yes to it covers.
type OpenApprovals struct {
	Report    approval.Report
	Addresses []NewAddress
}

// NewAddress is one address a person has to confirm (see AsksForAddress) with the connections that would send
// a secret there.
type NewAddress struct {
	// Address is the address as a person reads it, masked and printable.
	Address     string
	Connections []NewAddressConnection
	// origin is the address as configured. It keeps two apart that only look the same once masked.
	origin string
}

// NewAddressConnection is one connection of a NewAddress. Before is the address it was approved for, empty where
// there is none; CredentialsChanged says that only masked parts of the address differ from it.
type NewAddressConnection struct {
	Name               string
	Before             string
	CredentialsChanged bool
}

// ReadOpenApprovals reads what is open in cfg against the approvals v holds.
func ReadOpenApprovals(cfg *config.Config, v *vault.Vault) (OpenApprovals, error) {
	approvals, err := v.Approvals()
	if err != nil {
		return OpenApprovals{}, err
	}
	report, err := approval.Pending(cfg, v)
	if err != nil {
		return OpenApprovals{}, err
	}
	return OpenApprovals{Report: report, Addresses: newAddresses(approvals, report.Open)}, nil
}

func newAddresses(approvals map[string]vault.Approval, open []approval.Change) []NewAddress {
	var out []NewAddress
	for _, change := range open {
		if !AsksForAddress(approvals, change) {
			continue
		}
		connection := NewAddressConnection{Name: change.Connection}
		for _, field := range change.Fields {
			if field.Field == approval.FieldOrigin {
				connection.Before, connection.CredentialsChanged = field.Before, field.CredentialsChanged
			}
		}
		origin := change.After.Origin
		i := slices.IndexFunc(out, func(a NewAddress) bool { return a.origin == origin })
		if i < 0 {
			i = len(out)
			out = append(out, NewAddress{Address: approval.OriginText(origin), origin: origin})
		}
		out[i].Connections = append(out[i].Connections, connection)
	}
	return out
}

// covers reports whether a yes to shown also answers now: the same connections with the same scopes, and no
// address or removal that shown did not have.
func (shown OpenApprovals) covers(now OpenApprovals) bool {
	return slices.EqualFunc(shown.Report.Open, now.Report.Open, func(a, b approval.Change) bool {
		return a.Connection == b.Connection && a.UnconfirmedCertificates == b.UnconfirmedCertificates &&
			reflect.DeepEqual(a.After, b.After) && reflect.DeepEqual(a.Fields, b.Fields)
	}) && reflect.DeepEqual(shown.Addresses, now.Addresses) &&
		slices.Equal(shown.Report.RevocableStale(), now.Report.RevocableStale())
}

// Approve approves every open connection of shown and removes its revocable stale approvals (see
// approval.Report.RevocableStale). Where cfg or v no longer match shown, it changes nothing and returns
// ErrOpenApprovalsMoved.
func (shown OpenApprovals) Approve(ctx context.Context, cfg *config.Config, v *vault.Vault) (approved []string,
	staleRemoved int, warning string, err error) {
	now, err := ReadOpenApprovals(cfg, v)
	if err != nil {
		return nil, 0, "", err
	}
	if !shown.covers(now) {
		return nil, 0, "", ErrOpenApprovalsMoved
	}
	// No name would mean every open connection to approval.Approve.
	if len(now.Report.Open) > 0 {
		names := make([]string, len(now.Report.Open))
		for i, change := range now.Report.Open {
			names[i] = change.Connection
		}
		if approved, warning, err = approval.Approve(ctx, cfg, v, names); err != nil {
			return nil, 0, "", err
		}
	}
	if stale := now.Report.RevocableStale(); len(stale) > 0 {
		var staleWarning string
		if staleRemoved, staleWarning, err = approval.Revoke(ctx, v, stale); err != nil {
			return nil, 0, "", err
		}
		if warning == "" {
			warning = staleWarning
		}
	}
	return approved, staleRemoved, warning, nil
}
