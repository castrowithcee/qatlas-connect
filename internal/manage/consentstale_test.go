package manage

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// edit saves a change of the configuration as another window would.
func (f *consentFixture) edit(t *testing.T, change func(*config.Config)) {
	t.Helper()
	cfg := mustLoad(t, f.svc)
	change(cfg)
	if err := f.svc.store.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteCredentialRevokesNothingAfterAForeignChange(t *testing.T) {
	f := newConsentFixture(t)
	f.secrets.entries["lonely."+config.RoleRefreshToken] = consentRefresh
	cfg, rev, err := f.svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	f.edit(t, func(c *config.Config) { delete(c.Connections, "envy") })

	out, err := f.svc.DeleteCredential(context.Background(), grantedProof(t), cfg, rev, "lonely")
	if !errors.Is(err, config.ErrConflict) || out.Revocation != nil {
		t.Errorf("DeleteCredential() = %+v, %v, want a conflict without a revocation", out, err)
	}
	if sent := f.endpoints.sent("/revoke"); sent != nil {
		t.Errorf("revocations = %v, want none", sent)
	}
	if f.secrets.entries["lonely."+config.RoleRefreshToken] != consentRefresh {
		t.Error("the refresh token was removed")
	}
	if _, ok := mustLoad(t, f.svc).Credentials["lonely"]; !ok {
		t.Error("the credential was removed")
	}
}

// The configuration can change until the refresh token arrives, so each change happens during the exchange.
func TestConsentStoresNothingForAChangedCredential(t *testing.T) {
	unused := func(c *config.Config) {
		delete(c.Connections, "reader")
		delete(c.Connections, "writer")
		delete(c.Credentials, "cred")
	}
	for _, tt := range []struct {
		name   string
		change func(*config.Config)
		stored bool
	}{
		{"deleted", unused, false},
		{"replaced under the same name", func(c *config.Config) {
			entry := c.Credentials["cred"]
			entry.ID = ""
			c.Credentials["cred"] = entry
		}, false},
		{"other storage", func(c *config.Config) {
			entry := c.Credentials["cred"]
			entry.Type = config.CredentialTypeVault
			c.Credentials["cred"] = entry
		}, false},
		{"fewer scopes", func(c *config.Config) { delete(c.Connections, "writer") }, false},
		{"unrelated connection", func(c *config.Config) { delete(c.Connections, "envy") }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newConsentFixture(t)
			c := f.start(t)
			f.endpoints.exchange = func() (int, string) {
				f.edit(t, tt.change)
				return http.StatusOK, `{"access_token":"` + consentAccess + `","token_type":"Bearer","expires_in":600,` +
					`"refresh_token":"` + consentRefresh + `"}`
			}
			if err := c.Paste(answerURL(c, "state="+c.state+"&code="+consentCode)); err != nil {
				t.Fatal(err)
			}
			_, err := c.Wait(context.Background())
			if tt.stored {
				if err != nil || f.secrets.entries["cred."+config.RoleRefreshToken] != consentRefresh {
					t.Errorf("Wait() = %v, want the refresh token stored", err)
				}
				return
			}
			var consentErr *ConsentError
			if !errors.As(err, &consentErr) || consentErr.Reason != ConsentChanged {
				t.Errorf("Wait() = %v, want %s", err, ConsentChanged)
			}
			f.assertNothingStored(t)
		})
	}
}
