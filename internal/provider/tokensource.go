package provider

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// tokenReserve is how long before its expiry a cached token is renewed. It outlasts one invoke, so a token
// never expires during the call that took it.
const tokenReserve = 2 * time.Minute

const tokenOp = "access token"

const (
	// saveTimeout bounds storing a rotated refresh token, which runs detached from the call.
	saveTimeout = 30 * time.Second
	// grantTimeout bounds a renewal, so a provider that never answers cannot hold the credential's slot.
	grantTimeout = 2 * time.Minute
)

// TokenOptions are what a provider gives OpenTokenSource.
type TokenOptions struct {
	// Token is the provider's ProviderMetadata.Token.
	Token config.TokenMetadata
	// Grants holds the grant of every procedure the provider offers; a credential whose procedure has none
	// is unusable.
	Grants map[config.TokenProcedure]TokenGrant
	// SaveRefresh stores a rotated refresh token in place of old before the access token it came with is
	// used, and returns the refresh token stored afterwards, which later renewals use: rotated, or what
	// another run stored first. An error ends the call, since a rotated refresh token is never dropped
	// silently. Nil stores it where the credential keeps it (see secret.Resolver.StoreRefreshToken), which
	// is what every provider wants; a test replaces it.
	SaveRefresh func(ctx context.Context, old, rotated string) (string, error)
	// Cache holds the tokens; nil is the cache of the process.
	Cache *TokenCache
}

// TokenSource hands out the access tokens of one connection. It is opened per call: opening resolves the
// credential anew, so a vault keeps deciding whether the connection may use it, while the token itself
// comes from the cache whenever one is still valid.
type TokenSource struct {
	cache   *TokenCache
	key     tokenKey
	request TokenRequest
	grant   TokenGrant
	scopes  map[string][]string
	save    func(ctx context.Context, old, rotated string) (string, error)
	// reload reads the refresh token the credential stores now.
	reload func(ctx context.Context) (string, error)
	// begin and obtained keep a renewal apart from one of another process; see secret.Resolver.BeginRenewal.
	begin      func(ctx context.Context) (context.Context, func(), error)
	obtained   func()
	credential string
	red        *redact.Redactor

	// mu guards the refresh token of request, which a stored rotation replaces for every later grant, and
	// read, the refresh token last read from the credential.
	mu   sync.Mutex
	read string
}

// credentialValues are the token roles of a credential as a call resolved them.
type credentialValues struct {
	TokenSecrets
	refreshSource secret.Source
	// callerSum covers the values the caller of a vault process sent.
	callerSum [sha256.Size]byte
}

func resolveTokenRoles(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver) (credentialValues, error) {
	var values credentialValues
	fromCaller := sha256.New()
	for _, role := range []struct {
		name  string
		value *string
	}{
		{config.RoleClientID, &values.ClientID},
		{config.RoleClientSecret, &values.ClientSecret},
		{config.RoleRefreshToken, &values.RefreshToken},
		{config.RoleServiceAccountKey, &values.ServiceAccountKey},
	} {
		value, found, err := secrets.ResolveOptional(ctx, resolved.Credential, resolved.Secrets, role.name)
		if err != nil {
			return credentialValues{}, err
		}
		if !found {
			continue
		}
		*role.value, values.Trust = value.Secret, values.Trust.join(TrustOf(value))
		if role.name == config.RoleRefreshToken {
			values.refreshSource = value.Source
		}
		if value.FromCaller {
			_, _ = fmt.Fprintf(fromCaller, "%s\x00%s\x00", role.name, value.Secret)
		}
	}
	values.callerSum = [sha256.Size]byte(fromCaller.Sum(nil))
	return values, nil
}

// OpenTokenSource resolves the token roles of the connection's credential and picks its procedure. It ends
// before any request when the roles fit no procedure the provider offers, and when a consent is still
// missing; the errors name the credential, never a value.
func OpenTokenSource(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, opts TokenOptions) (*TokenSource, error) {
	values, err := resolveTokenRoles(ctx, resolved, secrets)
	if err != nil {
		return nil, err
	}
	unusable := func(format string) error {
		return &Error{Class: ClassCredentialUnusable, Op: tokenOp, Message: fmt.Sprintf(format, resolved.Credential)}
	}
	clientID, key := values.ClientID != "", values.ServiceAccountKey != ""
	procedure, ok := config.TokenProcedureOf(clientID, key, resolved.ServiceAccount)
	switch {
	case !ok && clientID && key:
		return nil, unusable("credential %q holds both a client ID and a service account key; remove one of them")
	case !ok && key:
		return nil, &Error{Class: ClassCredentialUnusable, Op: tokenOp, Message: fmt.Sprintf("credential %q holds "+
			"a service account key, while connection %q impersonates a service account, which needs a client ID",
			resolved.Credential, resolved.Name)}
	case !ok:
		return nil, unusable("credential %q holds neither a client ID nor a service account key")
	case opts.Grants[procedure] == nil:
		return nil, unusable("credential %q holds the roles of a procedure this provider does not offer")
	case procedure != config.TokenServiceAccount && values.RefreshToken == "":
		return nil, &Error{Class: ClassConsentRequired, Op: tokenOp, Message: fmt.Sprintf(
			"credential %q of connection %q has no consent yet; nothing was sent", resolved.Credential, resolved.Name)}
	}
	cache := opts.Cache
	if cache == nil {
		cache = processTokens
	}
	scopes := append([]string(nil), resolved.TokenScopes...)
	save := opts.SaveRefresh
	if save == nil {
		credential, entry := resolved.Credential, resolved.Secrets
		save = func(ctx context.Context, old, rotated string) (string, error) {
			return secrets.StoreRefreshToken(ctx, credential, entry, values.refreshSource, old, rotated)
		}
	}
	return &TokenSource{
		cache:  cache,
		reload: refreshReloader(secrets, resolved), read: values.RefreshToken,
		begin: func(ctx context.Context) (context.Context, func(), error) {
			return secrets.BeginRenewal(ctx, resolved.Credential, resolved.Secrets)
		},
		obtained: secrets.HasToken,
		key: tokenKey{
			provider: resolved.Provider, credential: resolved.Credential, credentialID: resolved.Secrets.ID,
			clientSum: secretSum(values.ClientID), accountKeySum: secretSum(values.ServiceAccountKey),
			callerSum: values.callerSum,
			procedure: procedure, scopes: strings.Join(scopes, " "), serviceAccount: resolved.ServiceAccount,
		},
		request: TokenRequest{Procedure: procedure, Secrets: values.TokenSecrets, Scopes: scopes,
			ServiceAccount: resolved.ServiceAccount},
		grant:      opts.Grants[procedure],
		scopes:     opts.Token.Scopes,
		save:       save,
		credential: resolved.Credential, red: red,
	}, nil
}

// Read sends a request of a reading tool, which build creates for an access token. On 401 it renews the
// token once and sends the request once more; whatever answers then is returned, so it never loops. 403
// renews nothing. The caller classifies the answer and closes its body.
func (s *TokenSource) Read(ctx context.Context, client *http.Client, tool string,
	build func(accessToken string) (*http.Request, error)) (*http.Response, error) {
	return s.do(ctx, client, tool, false, build)
}

// Mutate sends the one request of a changing tool. It is never repeated: on 401 the cached token is
// dropped, so the next call renews it, and the answer is returned for the caller to classify.
func (s *TokenSource) Mutate(ctx context.Context, client *http.Client, tool string,
	build func(accessToken string) (*http.Request, error)) (*http.Response, error) {
	return s.do(ctx, client, tool, true, build)
}

func (s *TokenSource) do(ctx context.Context, client *http.Client, tool string, mutation bool,
	build func(string) (*http.Request, error)) (*http.Response, error) {
	needed, ok := s.scopes[tool]
	if !ok {
		return nil, Fail(tool, "the tool declares no scopes, so no access token is sent for it")
	}
	token, err := s.tokenFor(ctx, "", tool, needed)
	if err != nil {
		return nil, err
	}
	resp, err := sendWithToken(client, build, token.Access)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	if mutation {
		s.cache.drop(s.key, token.Access)
		return resp, nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, ErrorBodyLimit))
	_ = resp.Body.Close()
	token, err = s.tokenFor(ctx, token.Access, tool, needed)
	if err != nil {
		return nil, err
	}
	return sendWithToken(client, build, token.Access)
}

// Check obtains an access token the way a call does and reports a scope of the connection it lacks.
func (s *TokenSource) Check(ctx context.Context) error {
	token, err := s.token(ctx, "")
	if err != nil {
		return err
	}
	return s.scopeError(tokenOp, s.missing(token, s.request.Scopes))
}

// TestTokenConnection is the connection test of a provider whose credential issues access tokens. It tells
// a missing consent, an expired or revoked one, a missing scope and a usable credential apart, without a
// token value. probe, when set, then makes the provider's smallest read with the source. A provider failure
// is the class with a nil error, as for every connection test.
func TestTokenConnection(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, opts TokenOptions, probe func(context.Context, *TokenSource) (Class, error)) (Class, error) {
	source, err := OpenTokenSource(ctx, resolved, secrets, red, opts)
	if err == nil {
		err = source.Check(ctx)
	}
	if err == nil && probe != nil {
		var class Class
		class, err = probe(ctx, source)
		if err == nil {
			return class, nil
		}
	}
	var failed *Error
	switch {
	case err == nil:
		return ClassOK, nil
	case errors.As(err, &failed):
		return failed.Class, nil
	}
	return "", err
}

func (s *TokenSource) tokenFor(ctx context.Context, stale, tool string, needed []string) (Token, error) {
	token, err := s.token(ctx, stale)
	if err != nil {
		return Token{}, err
	}
	if err := s.scopeError(tool, s.missing(token, needed)); err != nil {
		return Token{}, err
	}
	return token, nil
}

func (s *TokenSource) token(ctx context.Context, stale string) (Token, error) {
	token, err := s.cache.get(ctx, s.key, s.current().Secrets.RefreshToken, stale, s.fetch)
	if err != nil {
		return Token{}, err
	}
	s.obtained()
	// A cached token may come from a call of another redactor, such as an earlier request of a server.
	s.register(token.Access)
	return token, nil
}

// fetch runs the grant. Every value it returns is registered before anything else could print it, and a
// rotated refresh token is stored before the access token that came with it is handed out, also when the
// grant failed after the rotation, since the rotated token may be the only one the provider still accepts.
// Where another run stored its own rotation first, the access token still serves, and the refresh token that
// run stored is the one every later renewal redeems.
func (s *TokenSource) fetch(ctx context.Context) (Token, error) {
	if s.request.Procedure != config.TokenServiceAccount {
		renewal, end, err := s.begin(ctx)
		if err != nil {
			return Token{}, err
		}
		defer end()
		ctx = renewal
		if err := s.follow(ctx); err != nil {
			return Token{}, err
		}
	}
	request := s.current()
	if request.Procedure != config.TokenServiceAccount && request.Secrets.RefreshToken == "" {
		// The stored refresh token was removed since this source opened; a run never redeems none.
		return Token{}, &Error{Class: ClassConsentRequired, Op: tokenOp, Message: fmt.Sprintf(
			"credential %q has no consent any more; nothing was sent", s.credential)}
	}
	request.Register = s.register
	request.Rotate = s.rotate
	token, err := s.grant(ctx, request)
	s.register(token.Access, token.Refresh)
	if request.Procedure != config.TokenServiceAccount && token.Refresh != "" &&
		token.Refresh != request.Secrets.RefreshToken {
		stored, saveErr := s.rotate(ctx, token.Refresh)
		if saveErr != nil {
			return Token{}, saveErr
		}
		// The cache judges a later source by the refresh token it resolves, which is now the stored one.
		token.Refresh = stored
	}
	if err != nil {
		return Token{}, s.grantError(err)
	}
	if !validTokenValue(token.Access) {
		return Token{}, InvalidResponse(tokenOp, tokenSubject+" returned no usable bearer token")
	}
	return token, nil
}

// follow takes over the refresh token another renewal of this credential stored since this source last read
// it. A stored token that did not change leaves what the source holds: a source that cannot be written, such
// as an environment variable, keeps its old value after a rotation.
func (s *TokenSource) follow(ctx context.Context) error {
	stored, err := s.reload(ctx)
	if err != nil {
		return err
	}
	s.register(stored)
	s.mu.Lock()
	defer s.mu.Unlock()
	if stored != s.read {
		s.read, s.request.Secrets.RefreshToken = stored, stored
	}
	return nil
}

// rotate stores rotated in place of the refresh token the source redeems, unless it is that one already, and
// returns the refresh token stored afterwards: rotated, or what another run stored first.
func (s *TokenSource) rotate(ctx context.Context, rotated string) (string, error) {
	s.register(rotated)
	current := s.current().Secrets.RefreshToken
	if rotated == "" || rotated == current {
		return current, nil
	}
	// Storing outlives a call that ended after the answer, or the rotated token is lost.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	stored, err := s.save(ctx, current, rotated)
	if err != nil {
		return "", err
	}
	s.register(stored)
	s.mu.Lock()
	s.request.Secrets.RefreshToken = stored
	s.mu.Unlock()
	return stored, nil
}

func (s *TokenSource) current() TokenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.request
}

// grantError names the credential in a refused grant. A service account has no consent, so a grant its
// endpoint refuses is a rejected key.
func (s *TokenSource) grantError(err error) error {
	var failed *Error
	if !errors.As(err, &failed) || failed.Class != ClassConsentExpired {
		return err
	}
	named := *failed
	if s.request.Procedure == config.TokenServiceAccount {
		named.Class = ClassAuth
		named.Message = fmt.Sprintf("%s refused the service account key of credential %q", tokenSubject, s.credential)
		return &named
	}
	named.Message = fmt.Sprintf("%s no longer accepts the consent of credential %q: it expired or was revoked",
		tokenSubject, s.credential)
	return &named
}

func (s *TokenSource) missing(token Token, needed []string) []string {
	granted := token.Scopes
	if granted == nil {
		granted = s.request.Scopes
	}
	var missing []string
	for _, scope := range needed {
		if !slices.Contains(granted, scope) {
			missing = append(missing, scope)
		}
	}
	return missing
}

func (s *TokenSource) scopeError(op string, missing []string) error {
	if len(missing) == 0 {
		return nil
	}
	return &Error{Class: ClassScopeMissing, Op: op, Message: fmt.Sprintf(
		"the token of credential %q lacks the scope %s; nothing was sent", s.credential, strings.Join(missing, ", "))}
}

func (s *TokenSource) register(values ...string) {
	if s.red != nil {
		s.red.Add(values...)
	}
}

func sendWithToken(client *http.Client, build func(string) (*http.Request, error), access string) (*http.Response, error) {
	req, err := build(access)
	if err != nil {
		return nil, err
	}
	return client.Do(req)
}

// Trust is the Trust of the secret behind the access tokens of this source, for the client that sends them.
func (s *TokenSource) Trust() Trust { return s.request.Secrets.Trust }

// refreshReloader reads the refresh token the credential of resolved stores now, "" when it stores none.
func refreshReloader(secrets *secret.Resolver, resolved *config.Resolved) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		value, _, err := secrets.ResolveOptional(ctx, resolved.Credential, resolved.Secrets, config.RoleRefreshToken)
		return value.Secret, err
	}
}
