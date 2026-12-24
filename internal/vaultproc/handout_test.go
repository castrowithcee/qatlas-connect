package vaultproc

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// handOut is an Execute that answers a secret, which no real one does, so that a test sees what the process uses for a
// call. It also stores a refresh token, as the renewal of a call does with Store and as a predecessor asks for with
// Told.
func handOut(ctx context.Context, call *Call) Executed {
	var req handOutRequest
	var got handedOut
	err := json.Unmarshal(call.Request, &req)
	switch {
	case err != nil:
	case req.Get != nil:
		if req.Get.Scope != nil {
			call.Secrets.Bind(*req.Get.Scope)
			got.Value, got.Found, err = call.Secrets.Get(ctx, req.Get.Credential, req.Get.Role, *req.Get.Scope)
		}
	case req.Store != nil:
		call.Secrets.Bind(*req.Store.Scope)
		got.Value, err = call.Secrets.StoreRefreshToken(ctx, req.Store.Credential, *req.Store.Scope, req.Store.Old, req.Store.Value)
	case req.Told != nil:
		data, _ := json.Marshal(req.Told)
		err = answerError(call.Secrets.session.Vault(func(held *kitvaultproc.Held) error {
			return call.Secrets.process.takeRotated(held, data)
		}))
	}
	var code *kitvaultproc.Error
	if errors.As(err, &code) {
		got.Code = code.Code
	}
	for i, known := range handedOutErrors {
		if errors.Is(err, known) {
			got.Known = i + 1
		}
	}
	if err != nil {
		got.Error = err.Error()
	}
	outcome, _ := json.Marshal(got)
	return Executed{Outcome: outcome, Entry: callEntry}
}

type (
	handOutRequest struct {
		Get         *secretRequest
		Store, Told *storeRefreshRequest
	}
	handedOut struct {
		Value string
		Found bool
		// Error is the text of an error, Known its place in handedOutErrors and Code that of the kit.
		Error, Code string
		Known       int
	}
)

var handedOutErrors = []error{vault.ErrApprovalRequired, ErrUnreadable, vault.ErrApprovalsTampered, ErrNotRunning}

func (got handedOut) err() error {
	switch {
	case got.Known > 0:
		return handedOutErrors[got.Known-1]
	case got.Code != "":
		return &kitvaultproc.Error{Code: got.Code}
	case got.Error != "":
		return errors.New(got.Error)
	}
	return nil
}

func askHandOut(ctx context.Context, client *Client, req handOutRequest) (handedOut, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return handedOut{}, err
	}
	var got handedOut
	outcome, err := invokeWith(ctx, client, data)
	if err != nil {
		return handedOut{}, err
	}
	if err := json.Unmarshal(outcome, &got); err != nil {
		return handedOut{}, err
	}
	return got, got.err()
}

// usedSecret returns the secret the process uses for a call of the connection scope describes. client reaches a server
// of testVault.serve.
func usedSecret(t *testing.T, client *Client, credential, role string, scope vault.Scope) (string, bool, error) {
	t.Helper()
	got, err := askHandOut(withTimeout(t), client, handOutRequest{Get: &secretRequest{Credential: credential, Role: role, Scope: &scope}})
	return got.Value, got.Found, err
}
