package vaultproc

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// holds answers whether there is a secret for one role of one credential, and never the secret, only for a connection
// the vault approved as it is now. It restarts the idle period.
func (p *process) holds(_ context.Context, held *kitvaultproc.Held, body json.RawMessage) (any, error) {
	held.Touch()
	var req secretRequest
	if json.Unmarshal(body, &req) != nil || req.Credential == "" || req.Role == "" {
		return nil, errBadBody
	}
	d, err := p.current(held)
	if err != nil {
		return nil, err
	}
	defer d.wipe()
	_, found, err := d.secretOf(req)
	if err != nil {
		return nil, err
	}
	return heldResult{Found: found}, nil
}

// secretOf returns the value the document holds for req, which lasts until wipe. Only a connection the vault approved
// gets one.
func (d *document) secretOf(req secretRequest) (value []byte, found bool, err error) {
	roles, ok := d.Secrets[req.Credential]
	if !ok {
		return nil, false, nil
	}
	// A request that names no connection, or another credential than its connection reads, is refused the same
	// way as one the vault did not approve.
	if req.Scope == nil || !d.Bindings.AllowsRole(*req.Scope, req.Credential, req.Role) {
		return nil, false, &kitvaultproc.Error{Code: codeApproval}
	}
	value, found = roles[req.Role]
	return value, found, nil
}

// refreshed replaces the refresh token of the credential the request's connection reads in the vault on disk, opened
// with the process's key under the vault's write lock, only while it still holds the request's old value. The
// connection must be one the vault approved as it is now, the check every secret of a call passes, and no role but the
// refresh token is written. It returns the value stored afterwards, "" for none; each decision is logged with the
// connection and the outcome, never a value.
func (p *process) refreshed(held *kitvaultproc.Held, req storeRefreshRequest) (string, error) {
	fields := invokelog.Fields{Path: "cli", Operation: invokelog.OperationStoreRefreshToken, Effect: "update"}
	if req.Scope != nil {
		fields.Connection = req.Scope.Connection
	}
	refuse := func(code string) (string, error) {
		fields.Result = code
		p.logDecision(fields)
		return "", &kitvaultproc.Error{Code: code}
	}
	d, err := p.current(held)
	if err != nil {
		return "", err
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
	return current, nil
}
