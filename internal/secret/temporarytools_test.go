package secret

import (
	"context"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

func temporaryConnection(entries ...config.TemporaryRelease) *config.Resolved {
	resolved := wikiConnection()
	resolved.TemporaryTools = entries
	return resolved
}

func release(until string) config.TemporaryRelease {
	return config.TemporaryRelease{TemporaryTool: config.TemporaryTool{Tool: "bookstack.pages.delete", Until: until},
		Effects: []config.Effect{config.EffectDelete}}
}

// Adding a temporary tool to the file, or lengthening one, does not reach the secret; which entries run is no part
// of what was approved, so an end that passes changes nothing.
func TestTemporaryToolsOutsideTheVaultNeedAnApproval(t *testing.T) {
	r, v, _ := encryptedForwardVault(t)
	resolve := func(resolved *config.Resolved) error {
		_, err := r.Resolve(ForConnection(context.Background(), resolved), credName, vaultCred(), role)
		return err
	}
	if err := v.Approve([]vault.Scope{ScopeOf(wikiConnection())}); err != nil {
		t.Fatal(err)
	}
	if err := resolve(temporaryConnection(release("2030-01-02T12:00:00Z"))); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Errorf("Resolve() with an added tool = %v, want ErrApprovalRequired", err)
	}
	approved := temporaryConnection(release("2030-01-02T12:00:00Z"))
	if err := v.Approve([]vault.Scope{ScopeOf(approved)}); err != nil {
		t.Fatal(err)
	}
	approved.RunningTools = []string{"bookstack.pages.delete"}
	if err := resolve(approved); err != nil {
		t.Errorf("Resolve() while the tool runs = %v", err)
	}
	approved.RunningTools = nil
	if err := resolve(approved); err != nil {
		t.Errorf("Resolve() after its end = %v", err)
	}
	if err := resolve(temporaryConnection(release("2030-01-02T18:00:00Z"))); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Errorf("Resolve() after lengthening = %v, want ErrApprovalRequired", err)
	}
}
