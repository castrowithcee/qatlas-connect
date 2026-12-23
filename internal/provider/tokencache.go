package provider

import (
	"context"
	"crypto/sha256"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// TokenCache holds access tokens in memory only, one per form of a connection: credential, procedure,
// scopes and service account. Calls of one process that need a new token at the same time share one grant.
type TokenCache struct {
	mu      sync.Mutex
	entries map[tokenKey]*tokenEntry
	// slots holds one renewal slot per credential: two renewals of a credential redeem one refresh token, so
	// they run one after another whatever their scopes.
	slots map[string]chan struct{}
	now   func() time.Time
}

// NewTokenCache returns an empty cache that judges expiry by now.
func NewTokenCache(now func() time.Time) *TokenCache {
	return &TokenCache{entries: map[tokenKey]*tokenEntry{}, slots: map[string]chan struct{}{}, now: now}
}

var processTokens = NewTokenCache(time.Now)

// tokenKey is the form of a connection a token belongs to. The client ID and the key bind it to the
// credential's content as well, so a credential given another client or key never reuses a token. They are
// checksums, because the cache outlives every call and must not keep these secrets in memory.
type tokenKey struct {
	provider, credential, credentialID string
	clientSum, accountKeySum           [sha256.Size]byte
	procedure                          config.TokenProcedure
	scopes, serviceAccount             string
}

func secretSum(value string) [sha256.Size]byte { return sha256.Sum256([]byte(value)) }

type tokenEntry struct {
	token Token
	// basis is the refresh token the token was obtained with; a credential that now stores another one,
	// which is neither it nor the one the answer rotated to, was given a new consent.
	basis  string
	flight *tokenFlight
}

// tokenFlight is one grant under way that other calls wait for.
type tokenFlight struct {
	done  chan struct{}
	token Token
	err   error
	// ended is set when the call that ran the grant ended first, so its error is no answer for the others.
	ended bool
}

// get returns a token of key that is not stale and stays valid beyond the reserve, obtaining one with fetch
// when there is none. A call that asks while another obtains one waits for it and shares its outcome.
func (c *TokenCache) get(ctx context.Context, key tokenKey, basis, stale string,
	fetch func(context.Context) (Token, error)) (Token, error) {
	for {
		c.mu.Lock()
		entry := c.entries[key]
		if entry == nil {
			entry = &tokenEntry{}
			c.entries[key] = entry
		}
		if flight := entry.flight; flight != nil {
			c.mu.Unlock()
			select {
			case <-flight.done:
			case <-ctx.Done():
				return Token{}, ctx.Err()
			}
			if flight.ended && ctx.Err() == nil {
				continue
			}
			return flight.token, flight.err
		}
		if c.fresh(entry, basis, stale) {
			token := entry.token
			c.mu.Unlock()
			return token, nil
		}
		flight := &tokenFlight{done: make(chan struct{})}
		entry.flight = flight
		c.mu.Unlock()

		token, err := c.renew(ctx, key, fetch)

		c.mu.Lock()
		entry.flight = nil
		entry.token, entry.basis = Token{}, ""
		if err == nil && !token.Expiry.IsZero() {
			entry.token, entry.basis = token, basis
		}
		flight.token, flight.err, flight.ended = token, err, err != nil && ctx.Err() != nil
		c.mu.Unlock()
		close(flight.done)
		return token, err
	}
}

// renew runs fetch while it holds the renewal slot of the credential of key. Waiting ends with ctx of the
// waiting call alone, and the slot is free again when fetch returns, which grantTimeout bounds.
func (c *TokenCache) renew(ctx context.Context, key tokenKey,
	fetch func(context.Context) (Token, error)) (Token, error) {
	id := key.credentialID
	if id == "" {
		id = key.provider + "\x00" + key.credential + "\x00" + string(key.clientSum[:])
	}
	c.mu.Lock()
	slot := c.slots[id]
	if slot == nil {
		slot = make(chan struct{}, 1)
		c.slots[id] = slot
	}
	c.mu.Unlock()
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return Token{}, ctx.Err()
	}
	defer func() { <-slot }()
	ctx, cancel := context.WithTimeout(ctx, grantTimeout)
	defer cancel()
	return fetch(ctx)
}

func (c *TokenCache) fresh(entry *tokenEntry, basis, stale string) bool {
	token := entry.token
	return token.Access != "" && token.Access != stale &&
		(basis == entry.basis || token.Refresh != "" && basis == token.Refresh) &&
		c.now().Add(tokenReserve).Before(token.Expiry)
}

// drop forgets the token of key if it is still access.
func (c *TokenCache) drop(key tokenKey, access string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry := c.entries[key]; entry != nil && entry.token.Access == access {
		entry.token, entry.basis = Token{}, ""
	}
}
