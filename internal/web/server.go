// Package web serves a local, single-run browser overview of the configured providers, services,
// credentials, and connections. It never reads or publishes a secret value: the overview it renders is
// built by its caller from configuration and registry metadata alone.
package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Tester runs the same safe connection test internal/tui's own editor runs, for one saved connection by
// name. It is injected by the caller (see internal/cli/web.go's own connectionTester), exactly the way
// internal/tui.Tester is: this package knows no provider and resolves nothing on its own, so the browser's
// "Test this connection" button can never diverge from the TUI's own test path. A nil Tester leaves the
// button unusable, but every earlier route unaffected: a test server built for the overview and the admin
// guard alone (see New) never has to supply one.
type Tester func(ctx context.Context, connection string) (provider.Class, error)

// TokenTTL bounds how long the one-time access token stays valid before it must be discarded and a new
// run started. It is short: the token only ever has to survive the moment between printing it and a
// browser loading it.
const TokenTTL = 5 * time.Minute

// ProviderRow is one secretfree row of the provider overview.
type ProviderRow struct {
	Provider    string
	Description string
	Note        string
	Tools       int
	Connections int
	Configured  int
}

// ServiceRow is one secretfree row of the service overview: a technical endpoint of a provider. BaseURL is
// where the service is reached, never a credential.
type ServiceRow struct {
	Name     string
	Provider string
	BaseURL  string
}

// CredentialRow is one secretfree row of the credential overview: which source a credential names, never
// what it holds. It never carries Values (environment variable names for a credential of type "env"), so
// the overview stays free of anything that names where a secret currently lives.
type CredentialRow struct {
	Name     string
	Provider string
	Type     string
}

// ConnectionRow is one secretfree row of the connection overview: what a connection may do, never where it
// leads or what it authenticates with.
type ConnectionRow struct {
	Name        string
	Provider    string
	Description string
	Effects     string
	Tools       string
	// State is "active" or "disabled"; a disabled connection, or one past its active_until, keeps its
	// selection but serves nothing.
	State string
	// ActiveUntil is the limit of the connection as RFC 3339, empty without one.
	ActiveUntil string
}

// Overview is the secretfree content a coupled browser is shown, built from configuration and registry
// metadata alone.
type Overview struct {
	Providers   []ProviderRow
	Services    []ServiceRow
	Credentials []CredentialRow
	Connections []ConnectionRow
}

// OverviewSource reads the providers and services of the overview from the configuration as it is now. The
// server adds the credentials and connections itself. Without a configuration store it is asked with nil and
// its answer is shown as it is.
type OverviewSource func(cfg *config.Config) Overview

// Server is a local-only HTTP server that shows exactly one browser, coupled once with a one-time token,
// the overview of one qconnect run. It binds only to the IPv4 loopback interface and never accepts a
// connection whose declared Host or Origin names anything else.
type Server struct {
	listener net.Listener
	http     *http.Server
	addr     string
	base     string // the path of this run, see runpath.go
	tmpl     *template.Template

	// now is a seam so a test can move the clock without sleeping.
	now func() time.Time

	mu        sync.Mutex
	token     string
	tokenAt   time.Time
	tokenUsed bool
	// coupled is closed once the token is redeemed.
	coupled    chan struct{}
	sessionSet bool
	session    string
	csrf       string
	// pendingNotice is a short-lived, one-time hint for this run's one coupled session: a route that just
	// mutated something (see handleCreateConnection) sets it instead of carrying its message in a redirect's
	// own URL, and the next page that shows it consumes it, so it never sits in the address bar, browser
	// history, or a referrer. It never outlives the session it was set for (see close and redeem).
	pendingNotice string
	// offerFirstVault is set at coupling and spent by the first view (see firstvault.go).
	offerFirstVault bool
	// consent is the one consent this run waits for, started by the coupled session (see consent.go).
	consent *pendingConsent

	// vault is this run's vault, or nil when none is configured. The admin approval checks its live state
	// through it and never resolves or caches a secret of its own.
	vault *vault.Vault
	// adminTimeoutSource, when set, replaces the vault's admin session time, so a test can pick it without
	// storing it. A run never sets it; see adminTimeout.
	adminTimeoutSource func() time.Duration
	// admin is the admin approval: a session for an admin session time > 0, or, for 0, a one-shot approval
	// good for exactly the next mutation withAdminGuard lets through. Guarded by mu.
	admin manage.AdminSession

	// writeMu serializes every mutation this run's coupled session may make to config, keyring, or vault, so
	// two concurrent writes from the same session can never interleave.
	writeMu sync.Mutex

	// checkMu makes a request wait for a check of the vault key already in flight instead of passing it.
	// It is taken before writeMu, never while holding it.
	checkMu sync.Mutex

	// key is this run's own hold on the vault key (see vaultkey.go). Its lock is taken before mu.
	key *manage.KeyHold

	overview OverviewSource

	// svc, secrets, and redactor back the credential forms (see credential.go). They are nil in a test
	// that only exercises the overview and the admin guard, which never reaches a route that needs them.
	svc      *manage.Service
	secrets  *secret.Resolver
	redactor *redact.Redactor

	// tester runs the connection test the result page's own button offers (see connection.go). It is nil in
	// a test, or a run, that never wires one up, which only makes the button unusable, never any other route.
	tester Tester

	credTmpl *template.Template
}

// New starts listening on 127.0.0.1:0 (an OS-assigned port on the IPv4 loopback interface only) and
// returns a server ready to run. overview is asked on every view of the overview page. v is
// this run's vault, or nil when none is configured. How long an admin approval stays active is the admin
// session time of that vault's settings (see adminTimeout), read each time the approval is granted, renewed
// or spent, never from the configuration file.
//
// svc and secrets back the credential forms (see credential.go): svc loads and saves the configuration
// file this run uses and completes every write, and secrets is the same resolver the rest of this run
// reads and writes credentials through. redactor removes secret values from anything a credential form's own error text might otherwise
// carry. All three may be nil, which leaves the overview and the admin approval usable and every credential
// route refusing with a fixed, generic error, never a partial write: a test that only exercises those two
// never has to build a management service or a resolver of its own.
//
// tester runs the connection test the result page's "Test this connection" button offers (see
// connection.go and internal/cli/web.go's own connectionTester); nil leaves the button unusable without
// affecting anything else this run serves.
func New(overview OverviewSource, v *vault.Vault, svc *manage.Service,
	secrets *secret.Resolver, redactor *redact.Redactor, tester Tester) (*Server, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	token, err := randomToken()
	if err != nil {
		_ = listener.Close()
		return nil, err
	}
	base, err := newRunPath()
	if err != nil {
		_ = listener.Close()
		return nil, err
	}
	s := &Server{
		base:     base,
		listener: listener,
		addr:     listener.Addr().String(),
		now:      time.Now,
		token:    token,
		coupled:  make(chan struct{}),
		overview: overview,
		vault:    v,
		svc:      svc,
		secrets:  secrets,
		redactor: redactor,
		tester:   tester,
	}
	s.admin = manage.NewAdminSession(true, func() time.Time { return s.now() })
	s.key = manage.NewKeyHold(v, func() time.Time { return s.now() }, nil)
	s.tokenAt = s.now()
	if err := s.parseTemplates(); err != nil {
		_ = listener.Close()
		return nil, err
	}
	s.http = &http.Server{Handler: s.mux()}
	return s, nil
}

// parseTemplates parses both template sets with the functions that place their links below the run's path.
func (s *Server) parseTemplates() error {
	var err error
	s.tmpl, err = template.New("overview").Funcs(layoutFuncs).Funcs(s.templateFuncs()).
		Parse(layoutTemplates + findingTemplates + overviewTemplate)
	if err != nil {
		return err
	}
	s.credTmpl, err = template.New("credentials").Funcs(layoutFuncs).Funcs(s.templateFuncs()).
		Parse(layoutTemplates + credentialTemplates + payloadTemplates + renameTemplates + serviceCertsTemplates + storageTemplates +
			findingTemplates + consentTemplates + firstVaultTemplates)
	return err
}

// randomToken returns a cryptographically random, URL-safe, one-time value.
func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// randomSession returns a cryptographically random session value, distinct from any access token so a
// leaked or logged token can never stand in for the browser session it once created.
func randomSession() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// randomCSRF returns a cryptographically random value, distinct from the session cookie, that a coupled
// session's own form must echo back as proof it, and not some other origin, submitted the request.
func randomCSRF() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// URL returns the one-time coupling link this run's browser must open first.
func (s *Server) URL() string {
	return fmt.Sprintf("http://%s%s?token=%s", s.addr, s.path("/"), s.token)
}

// Coupled returns a channel that is closed once a browser has redeemed the one-time token.
func (s *Server) Coupled() <-chan struct{} { return s.coupled }

// Addr returns the 127.0.0.1 address, with the OS-assigned port, this run listens on.
func (s *Server) Addr() string { return s.addr }

// Run serves requests until ctx is cancelled, then closes the listener and discards the session and
// token, so nothing of this run answers again. It never terminates the process and never takes over a
// port another process already holds: New already bound the actual port before Run is called.
func (s *Server) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() { errCh <- s.http.Serve(s.listener) }()
	watchCtx, stopWatch := context.WithCancel(ctx)
	watched := make(chan struct{})
	go func() { defer close(watched); s.watchVault(watchCtx) }()
	defer func() { stopWatch(); <-watched }()
	select {
	case <-ctx.Done():
		s.close()
		<-errCh
		return nil
	case err := <-errCh:
		return err
	}
}

// close shuts the listener down and discards every credential of this run, so a request arriving after
// Close is never coupled and never sees the overview again. It also discards this run's admin approval,
// whatever it was: stopping the process is exactly what "stopping the process discards the approval" means.
func (s *Server) close() {
	_ = s.http.Close()
	s.mu.Lock()
	s.tokenUsed = true
	s.sessionSet = false
	s.session = ""
	s.csrf = ""
	s.admin.End()
	s.pendingNotice = ""
	consent := s.consent
	s.consent = nil
	s.mu.Unlock()
	if consent != nil {
		consent.consent.Close()
	}
}

// setNotice stores text as the coupled session's own one-time hint, replacing whatever it held before.
func (s *Server) setNotice(text string) {
	s.mu.Lock()
	s.pendingNotice = text
	s.mu.Unlock()
}

// takeNotice returns the coupled session's one-time hint and clears it, so the next page that asks finds
// nothing left to show a second time.
func (s *Server) takeNotice() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	notice := s.pendingNotice
	s.pendingNotice = ""
	return notice
}

const sessionCookieName = "qatlas_web_session"

// startPath is where a redeemed token redirects to. A browser that came from a local file withholds the
// SameSite=Strict session cookie along the whole redirect chain, so the overview is only reachable by a
// navigation this origin starts itself, which the refresh of startPage is.
const startPath = "/start"

const startPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>qconnect</title>
<meta http-equiv="refresh" content="0;url=%[1]s"></head>
<body><p><a href="%[1]s">Continue to qconnect</a></p></body></html>
`

func (s *Server) handleStart(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, startPage, s.path("/"))
}

func (s *Server) mux() http.Handler {
	mux := s.serviceMux()
	mux.HandleFunc("GET /{$}", s.handleRoot)
	mux.HandleFunc("GET "+startPath, s.handleStart)
	mux.HandleFunc("GET "+stylesheetPath, s.withSession(s.handleStylesheet))
	mux.HandleFunc("GET "+scriptPrefix+"{name}", s.withSession(s.handleScript))
	mux.HandleFunc("POST "+targetListPath, s.withTargetGuard(s.handleTargetList))
	mux.HandleFunc("POST "+targetResolvePath, s.withTargetGuard(s.handleTargetResolve))
	mux.HandleFunc("POST /admin", s.withSessionGuard(s.handleAdminAuth))
	mux.HandleFunc("GET "+firstVaultPath, s.withSession(s.handleFirstVaultForm))
	mux.HandleFunc("POST "+firstVaultPath, s.withSessionGuard(s.handleCreateFirstVault))
	mux.HandleFunc("GET /credentials/new", s.withSession(s.handleNewCredentialForm))
	mux.HandleFunc("POST /credentials/new", s.withAdminGuard(s.handleCreateCredential))
	mux.HandleFunc("GET /credentials/new/payload", s.withSession(s.handleNewPayloadForm))
	mux.HandleFunc("POST /credentials/new/payload", s.withAdminGuard(s.handleCreatePayload))
	mux.HandleFunc("GET /credentials/{name}", s.withSession(s.handleCredentialForm))
	mux.HandleFunc("POST /credentials/{name}/payload", s.withAdminGuard(s.handleSavePayload))
	mux.HandleFunc("POST /credentials/{name}/role", s.withAdminGuard(s.handleReplaceRole))
	mux.HandleFunc("POST /credentials/{name}/consent", s.withAdminProof(s.handleStartConsent))
	mux.HandleFunc("POST /credentials/{name}/revoke", s.withAdminProof(s.handleRevokeConsent))
	mux.HandleFunc("GET /credentials/{name}/rename", s.withSession(s.handleRenameCredentialPlan))
	mux.HandleFunc("POST /credentials/{name}/rename", s.withAdminGuard(s.handleRenameCredentialConfirm))
	mux.HandleFunc("GET /connections/new", s.withSession(s.handleConnectionsNew))
	mux.HandleFunc("GET /connections/new/review", s.withSession(s.handleConnectionReview))
	mux.HandleFunc("POST /connections/new/review", s.withAdminGuard(s.handleCreateConnection))
	mux.HandleFunc("GET /connections/{name}", s.withSession(s.handleConnectionResult))
	mux.HandleFunc("POST /connections/{name}/forward", s.withAdminGuard(s.handleSetForward))
	mux.HandleFunc("GET /connections/{name}/rename", s.withSession(s.handleRenameConnectionPlan))
	mux.HandleFunc("POST /connections/{name}/rename", s.withAdminGuard(s.handleRenameConnectionConfirm))
	mux.HandleFunc("GET "+findingPlanPath, s.withSession(s.handleFindingPlan))
	mux.HandleFunc("POST "+findingRunPath, s.withAdminGuard(s.handleFindingRun))
	mux.HandleFunc("POST /connections/{name}/test", s.withSessionGuard(s.handleTestConnection))
	return s.withSecurityHeaders(s.withLocalBoundary(s.withVaultRule(s.belowRunPath(mux))))
}

// withVaultRule applies the vault key rules before any request is served.
func (s *Server) withVaultRule(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.enforceVaultRule(r.Context())
		next.ServeHTTP(w, r)
	})
}

// withSession is the baseline every read-only credential page needs: this run's one coupled browser
// session, and nothing beyond it. It never parses a body and never checks an Origin or a CSRF value, unlike
// withSessionGuard, because a GET carries no form and has no effect to protect. It also renews the admin
// approval's idle deadline, the same way handleRoot already does for the overview.
func (s *Server) withSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || !s.validSession(cookie.Value) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		s.touchAdminIfActive()
		next(w, r)
	}
}

// withSecurityHeaders adds the headers every response of this server carries, whatever it answers:
// nothing is ever cached, no referrer ever leaves for another origin, and a content security policy keeps a
// browser from loading anything but the document itself and its own stylesheet and embedded scripts, from
// connecting anywhere but back to it, and from submitting forms anywhere but back to it. No inline script
// is ever allowed.
func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		// same-origin, not no-referrer: no-referrer makes a browser send "Origin: null" on form POSTs.
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy",
			"default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'none'; "+
				"base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// withLocalBoundary refuses a request that does not name this run's own loopback address as its Host, and
// one whose Origin, when it sends one at all, names anything else. Neither check ever explains itself
// beyond "forbidden": the reason is never handed to a caller that failed either check. A mutating route
// additionally requires an Origin at all (see withSessionGuard), since an absent one there proves nothing
// about where the request came from; this boundary alone stays permissive about a missing Origin so an
// ordinary GET, and an unknown method's own 405 from the mux, are unaffected by it.
func (s *Server) withLocalBoundary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.addr {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+s.addr {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleRoot either redeems a one-time token, or shows the overview to an already coupled browser. It
// serves exactly one route, the root of the run path with the GET method; every other path or method is
// refused before this handler is ever reached, by the ServeMux's own routing.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil && s.validSession(cookie.Value) {
		s.touchAdminIfActive()
		if s.takeFirstVaultOffer() && manage.VaultMissing(s.vault) {
			s.redirect(w, r, firstVaultPath)
			return
		}
		s.renderOverview(w, "")
		return
	}
	if token := r.URL.Query().Get("token"); token != "" {
		session, ok := s.redeem(token)
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName,
			Value:    session,
			Path:     s.path("/"),
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		// The token leaves the URL once it is redeemed, so it never sits in browser history, a bookmark, or
		// a referrer.
		s.redirect(w, r, startPath)
		return
	}
	http.Error(w, "forbidden", http.StatusForbidden)
}

// redeem checks token in constant time against the one this run printed, refuses one already used or
// past TokenTTL, and on success starts this run's single browser session and consumes the token so it can
// never be redeemed again.
func (s *Server) redeem(token string) (session string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tokenUsed || s.now().After(s.tokenAt.Add(TokenTTL)) {
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1 {
		return "", false
	}
	newSession, err := randomSession()
	if err != nil {
		return "", false
	}
	csrf, err := randomCSRF()
	if err != nil {
		return "", false
	}
	s.tokenUsed = true
	s.offerFirstVault = true
	close(s.coupled)
	s.session = newSession
	s.sessionSet = true
	s.csrf = csrf
	// A freshly coupled session starts every run's admin approval from scratch, whatever an earlier
	// coupling of this same run once had: close() already clears it when a session ends, but a fresh
	// redeem is the other place an approval must never carry over from.
	s.admin.End()
	return newSession, true
}

// validSession reports, in constant time, whether cookie is this run's current, still-open session.
func (s *Server) validSession(cookie string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.sessionSet {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookie), []byte(s.session)) == 1
}

// pageData is what the overview template renders: the secretfree Overview, together with this run's
// current admin status and, only while an approval still needs proving, the CSRF value its own masked form
// carries as a hidden field. adminError is never anything but a fixed, generic string: it never carries a
// vault's own error text, so nothing about why a passphrase failed ever reaches the page.
type pageData struct {
	Overview
	AdminActive        bool
	AdminUnprotected   bool
	VaultNoPassphrase  bool
	VaultMissing       bool
	VaultKept          bool
	AdminRemainingText string
	AdminError         string
	CSRF               string
	// CredentialsUsable reports whether this run was given a configuration store and a resolver at all, so
	// the overview page can hide the credential links rather than send a browser to a route that can only
	// ever refuse.
	CredentialsUsable bool
	// LoadError says why the configuration could not be read; the page then shows no entries at all.
	LoadError string
	// Findings are the renames the vault shows that the configuration does not (see renamefind.go).
	Findings []findingView
}

// credentialRows returns the Credentials section of the overview.
func (s *Server) credentialRows(cfg *config.Config) []CredentialRow {
	rows := make([]CredentialRow, 0, len(cfg.Credentials))
	for _, name := range sortedNames(cfg.Credentials) {
		cred := cfg.Credentials[name]
		rows = append(rows, CredentialRow{Name: name, Provider: cred.Provider, Type: s.redact(credentialTypeText(cfg, name))})
	}
	return rows
}

// loadOverview builds the whole overview and its findings from the configuration file as it is now, so every
// section shows the same state.
func (s *Server) loadOverview() (Overview, []findingView, error) {
	if s.svc == nil {
		return s.overview(nil), nil, nil
	}
	cfg, err := s.loadConfig()
	if err != nil {
		return Overview{}, nil, err
	}
	overview := s.overview(cfg)
	overview.Credentials = s.credentialRows(cfg)
	overview.Connections = s.connectionRows(cfg)
	return overview, s.findingViews(cfg, "", ""), nil
}

// sortedNames returns the keys of m in stable, ascending order. It is web's own copy of the same one-line
// helper internal/cli keeps for the same purpose: too small to be worth a shared package for.
func sortedNames[V any](m map[string]V) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// renderOverview shows the coupled browser this run's overview together with its admin status: active with
// remaining time, not active with the masked passphrase form, or unprotected because this run's vault holds
// no passphrase to prove at all. adminError, when not empty, is the one generic line a failed passphrase
// attempt on the browser form is shown.
func (s *Server) renderOverview(w http.ResponseWriter, adminError string) {
	s.mu.Lock()
	required, stateErr := s.adminRequiredLocked()
	unprotected := stateErr == nil && !required
	active := s.adminActiveLocked()
	var remaining string
	switch {
	case active && required && s.admin.SingleUse():
		remaining = "the next change only"
	case active && required && s.admin.Remaining() > 0:
		remaining = s.admin.Remaining().Round(time.Minute).String() + " left"
	}
	csrf := s.csrf
	s.mu.Unlock()

	overview, findings, err := s.loadOverview()
	var loadError string
	if err != nil {
		loadError = s.redact(err.Error())
	}
	data := pageData{
		Findings:           findings,
		Overview:           overview,
		AdminActive:        active,
		VaultMissing:       manage.VaultMissing(s.vault),
		AdminUnprotected:   unprotected,
		VaultNoPassphrase:  manage.VaultStateOf(s.vault, manage.VaultProcess{}).Kind == manage.VaultUnencrypted,
		VaultKept:          manage.VaultKept(context.Background(), s.vault),
		AdminRemainingText: remaining,
		AdminError:         adminError,
		CSRF:               csrf,
		CredentialsUsable:  s.svc != nil && s.secrets != nil,
		LoadError:          loadError,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.Execute(w, data); err != nil {
		// A template failure is a programming error; nothing of it ever reaches the response as a detail.
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
