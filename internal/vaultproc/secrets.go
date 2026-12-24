package vaultproc

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// get answers one role of one credential, only for a connection the vault approved as it is now. A get
// restarts the idle period, as the only request that does.
func (p *process) get(_ context.Context, held *kitvaultproc.Held, body json.RawMessage) (any, error) {
	held.Touch()
	var req secretRequest
	if json.Unmarshal(body, &req) != nil || req.Credential == "" || req.Role == "" {
		return nil, errBadBody
	}
	result, err := p.secretOf(held, req)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// secretOf is get for a request already read.
func (p *process) secretOf(held *kitvaultproc.Held, req secretRequest) (getResult, error) {
	d, err := p.current(held)
	if err != nil {
		return getResult{}, err
	}
	defer d.wipe()
	return d.secretOf(req)
}

func (d *document) secretOf(req secretRequest) (getResult, error) {
	roles, ok := d.Secrets[req.Credential]
	if !ok {
		return getResult{}, nil
	}
	// A get that names no connection, or another credential than its connection reads, is refused the same
	// way as one the vault did not approve.
	if req.Scope == nil || !d.Bindings.AllowsRole(*req.Scope, req.Credential, req.Role) {
		return getResult{}, &kitvaultproc.Error{Code: codeApproval}
	}
	value, ok := roles[req.Role]
	if !ok {
		return getResult{}, nil
	}
	return getResult{Found: true, Value: string(value)}, nil
}

// storeRefresh replaces the refresh token of the credential the request's connection reads in the vault on
// disk, opened with the process's key under the vault's write lock, only while it still holds the request's
// old value. The connection must be one the vault approved as it is now, the same check a get makes, and no role
// but the refresh token is written. The answer carries the value stored afterwards, which the connection may
// read anyway; each decision is logged with the connection and the outcome, never a value.
func (p *process) storeRefresh(_ context.Context, held *kitvaultproc.Held, body json.RawMessage) (any, error) {
	var req storeRefreshRequest
	if json.Unmarshal(body, &req) != nil {
		return nil, errBadBody
	}
	result, err := p.refreshed(held, req)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// refreshed is storeRefresh for a request already read.
func (p *process) refreshed(held *kitvaultproc.Held, req storeRefreshRequest) (getResult, error) {
	fields := invokelog.Fields{Path: "cli", Operation: invokelog.OperationStoreRefreshToken, Effect: "update"}
	if req.Scope != nil {
		fields.Connection = req.Scope.Connection
	}
	refuse := func(code string) (getResult, error) {
		fields.Result = code
		p.logDecision(fields)
		return getResult{}, &kitvaultproc.Error{Code: code}
	}
	d, err := p.current(held)
	if err != nil {
		return getResult{}, err
	}
	defer d.wipe()
	approved := req.Scope != nil && req.Credential != "" && req.Credential == req.Scope.Credential &&
		d.Bindings.AllowsRole(*req.Scope, req.Credential, req.Role)
	switch {
	case req.Role != config.RoleRefreshToken:
		return refuse(codeRoleRefused)
	case !approved:
		return refuse(codeApproval)
	case req.Old == "" || req.Value == "":
		return refuse(codeBadRequest)
	}
	v, err := vault.OpenWithKey(p.vaultDir, held.Identity())
	if err != nil {
		return refuse(codeStoreFailed)
	}
	current, replaced, err := v.ReplaceRole(req.Credential, req.Role, req.Old, req.Value)
	if err != nil {
		return refuse(codeStoreFailed)
	}
	p.succession.replaced(req.Credential, current)
	fields.Result = "success"
	if !replaced {
		fields.Result = "conflict"
	}
	p.logDecision(fields)
	return getResult{Found: current != "", Value: current}, nil
}
