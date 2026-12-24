package vaultproctest

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

type secretRequest struct {
	Credential, Role string
	Scope            vault.Scope
}

type secretAnswer struct {
	Value              string
	Found, NotApproved bool
	Error              string
}

// HandOut is an Execute that answers a secret, which no real one does, so that Secret can tell what a server of
// vaultproc.NewServer uses for a call.
func HandOut(ctx context.Context, call *vaultproc.Call) vaultproc.Executed {
	var req secretRequest
	var got secretAnswer
	err := json.Unmarshal(call.Request, &req)
	if err == nil {
		call.Secrets.Bind(req.Scope)
		got.Value, got.Found, err = call.Secrets.Get(ctx, req.Credential, req.Role, req.Scope)
	}
	if err != nil {
		got.Error, got.NotApproved = err.Error(), errors.Is(err, vault.ErrApprovalRequired)
	}
	outcome, _ := json.Marshal(got)
	return vaultproc.Executed{Outcome: outcome, Entry: invokelog.Fields{Path: "cli", Operation: "test.secret.get",
		Effect: "read", Result: "success"}}
}

// Secret returns the secret a server with HandOut uses in one role of credential for a call of the connection scope
// describes. vault.ErrApprovalRequired means the vault has not approved it as scope describes it.
func Secret(ctx context.Context, client *vaultproc.Client, credential, role string, scope vault.Scope) (string, bool, error) {
	request, err := json.Marshal(secretRequest{Credential: credential, Role: role, Scope: scope})
	if err != nil {
		return "", false, err
	}
	answer, err := client.Invoke(ctx, vaultproc.Invocation{Request: request})
	if answer != nil {
		defer func() { _ = answer.Logged(nil) }()
	}
	if err != nil {
		return "", false, err
	}
	var got secretAnswer
	if err := json.Unmarshal(answer.Outcome, &got); err != nil {
		return "", false, err
	}
	switch {
	case got.NotApproved:
		return "", false, vault.ErrApprovalRequired
	case got.Error != "":
		return "", false, errors.New(got.Error)
	}
	return got.Value, got.Found, nil
}
