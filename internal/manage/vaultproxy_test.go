package manage

import (
	"context"
	"net/http"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

const ownProxy = "http://proxy.example.invalid:3128"

func setOwnProxy(t *testing.T, v *vault.Vault) {
	t.Helper()
	settings := vault.DefaultSettings()
	settings.Proxy = ownProxy
	if err := v.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
}

// The requests of a target choice, of a saved connection and of a draft, follow the settings of the vault their secret
// comes from.
func TestTargetReadsFollowTheVaultSettings(t *testing.T) {
	v := draftVault(t)
	setOwnProxy(t, v)
	f := newBrowseFixture(t, v)
	var got string
	f.svc = f.svc.WithTargetSource(TargetSource{
		List: func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
			_ config.TargetListRequest) (config.TargetPage, error) {
			if secrets == nil {
				secrets = f.own
			}
			got = secret.VaultSettings(secrets.ForConnection(ctx, resolved)).Proxy
			return config.TargetPage{}, nil
		},
		ResolveURL: func(context.Context, *config.Resolved, *secret.Resolver, string, string) ([]config.TargetEntry, error) {
			return nil, nil
		},
	})
	request := config.TargetListRequest{Kind: "space"}
	if _, _, err := f.svc.ListDraftTargets(t.Context(), grantedProof(t), vaultDraft(), request); err != nil || got != ownProxy {
		t.Errorf("draft: %v, proxy %q, want the own proxy", err, got)
	}
	got = ""
	if _, _, err := f.svc.ListTargets(t.Context(), grantedProof(t), "docs", request); err != nil || got != ownProxy {
		t.Errorf("saved connection: %v, proxy %q, want the own proxy", err, got)
	}
}

// settingsSeen is a transport that keeps the proxy setting each request follows, by its path.
type settingsSeen struct {
	*tokenEndpoints
	proxies map[string]string
}

func (s settingsSeen) RoundTrip(req *http.Request) (*http.Response, error) {
	s.proxies[req.URL.Path] = secret.VaultSettings(req.Context()).Proxy
	return s.tokenEndpoints.RoundTrip(req)
}

func TestConsentRequestsFollowTheVaultSettings(t *testing.T) {
	f := newConsentFixture(t)
	f.secrets.vault = draftVault(t)
	setOwnProxy(t, f.secrets.vault)
	seen := settingsSeen{f.endpoints, map[string]string{}}
	f.svc = f.svc.WithConsentSource(func(id string) (provider.OAuth, bool) {
		return provider.OAuth{AuthorizeURL: "https://login.sample.invalid/authorize", Transport: seen,
			TokenURL: "https://login.sample.invalid/token", RevokeURL: "https://login.sample.invalid/revoke"}, id == "sample"
	})
	c := f.start(t)
	if err := c.Paste(answerURL(c, "state="+c.state+"&code="+consentCode)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RevokeConsent(t.Context(), f.proof, "cred"); err != nil {
		t.Fatal(err)
	}
	if seen.proxies["/token"] != ownProxy || seen.proxies["/revoke"] != ownProxy {
		t.Errorf("proxies of the requests = %v, want the own one for both", seen.proxies)
	}
}
