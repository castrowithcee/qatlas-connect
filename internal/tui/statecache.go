package tui

import (
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// vaultCache is what drawing shows of the vault, its approvals and tokens, and the renames found in it. Each
// part is read on first use and kept until dropVaultCache. It holds no secret and no token value.
type vaultCache struct {
	key       vaultCacheKey
	place     func() manage.VaultState
	own       func() ownVault
	roles     func() manage.VaultRoles
	tokens    func() ([]tokenEntry, string)
	approvals func() (approval.Report, string)
	noneKept  func() bool
	renames   func() []renameFinding
	forwards  map[string]manage.ForwardBinding
}

// ownVault is the state of the vault as this process alone finds it, whatever a vault process holds.
type ownVault struct {
	configured bool
	state      vault.State
	err        error
}

// vaultCacheKey is the state in memory the cache was read for: a cache of any other is never used.
type vaultCacheKey struct {
	cfg             *config.Config
	lang            i18n.Lang
	processUnlocked bool
	processEndsAt   time.Time
	keyGen          int
	admin           bool
}

func (m *Model) vaultCacheKey() vaultCacheKey {
	return vaultCacheKey{cfg: m.cfg, lang: uiLang, processUnlocked: m.vaultProcessUnlocked,
		processEndsAt: m.vaultProcessEndsAt, keyGen: m.vaultKeyGen, admin: m.adminSessionActive()}
}

// vaultRead is the only way to what the vault holds for showing it. While a message that may change it is being
// handled nothing is kept, so a handler reads what it just wrote.
func (m *Model) vaultRead() *vaultCache {
	key := m.vaultCacheKey()
	if m.vaultHeld != nil && m.vaultHeld.key == key {
		return m.vaultHeld
	}
	c := &vaultCache{
		key:       key,
		place:     sync.OnceValue(m.readVaultPlace),
		own:       sync.OnceValue(m.readOwnVault),
		roles:     sync.OnceValue(m.readVaultRoles),
		tokens:    sync.OnceValues(m.readTokens),
		approvals: sync.OnceValues(m.readApprovals),
		noneKept:  sync.OnceValue(m.readApprovalsMissing),
		renames:   sync.OnceValue(m.readRenameFindings),
		forwards:  map[string]manage.ForwardBinding{},
	}
	if !m.vaultChanging {
		m.vaultHeld = c
	}
	return c
}

func (m *Model) vaultProcessView() manage.VaultProcess {
	return manage.VaultProcess{Unlocked: m.vaultProcessUnlocked, EndsAt: m.vaultProcessEndsAt}
}

func (m *Model) readVaultPlace() manage.VaultState {
	return manage.VaultStateOf(m.secrets.Vault(), m.vaultProcessView())
}

func (m *Model) readOwnVault() ownVault {
	v := m.secrets.Vault()
	if v == nil {
		return ownVault{}
	}
	state, err := v.State()
	return ownVault{configured: true, state: state, err: err}
}

func (m *Model) readVaultRoles() manage.VaultRoles {
	return manage.VaultRolesOf(m.secrets.Vault(), m.vaultProcessView())
}

// readApprovalsMissing reports a vault that holds no approvals at all; see vault.Vault.ApprovalsMissing.
func (m *Model) readApprovalsMissing() bool {
	v := m.secrets.Vault()
	if v == nil {
		return false
	}
	missing, err := v.ApprovalsMissing()
	return err == nil && missing
}

// forwardBinding is manage.Service.ForwardBinding, asked once per credential.
func (c *vaultCache) forwardBinding(m *Model, credential string) manage.ForwardBinding {
	binding, ok := c.forwards[credential]
	if !ok {
		binding = m.svc.ForwardBinding(m.cfg, credential)
		c.forwards[credential] = binding
	}
	return binding
}

// dropVaultCache is the one place that forgets what was read, so the next use reads it anew.
func (m *Model) dropVaultCache() { m.vaultHeld = nil }

// handleFresh drops the cache for the handling of msg and once more when the returned function ends it. Every
// message counts as a change unless movesOnly knows better: one nobody thought of costs a read, never an old state.
func (m *Model) handleFresh(msg tea.Msg) (end func()) {
	if m.movesOnly(msg) {
		return func() {}
	}
	outer := m.vaultChanging
	m.dropVaultCache()
	m.vaultChanging = true
	return func() {
		m.dropVaultCache()
		m.vaultChanging = outer
	}
}

// readOnce lets a list or a frame that is built while a message is handled read the vault once instead of once
// a row. Nothing it calls may change the vault.
func (m *Model) readOnce() (end func()) {
	if !m.vaultChanging {
		return func() {}
	}
	m.dropVaultCache()
	m.vaultChanging = false
	return func() {
		m.dropVaultCache()
		m.vaultChanging = true
	}
}

// moveActions are the keys that move a focus, a marker or a scroll position and never act on an entry.
var moveActions = []action{actUp, actDown, actPageUp, actPageDown, actHome, actEnd, actLeft, actRight, actNext, actPrev}

// movesOnly reports whether msg is input that only moves something or types text. A batch and a paste come back
// as messages of their own.
func (m *Model) movesOnly(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case kittui.InputBatch, tea.PasteMsg, tea.WindowSizeMsg, tea.MouseMotionMsg, tea.MouseWheelMsg:
		return true
	case tea.MouseReleaseMsg:
		// A release that ends a held press runs the click.
		return !m.selection.Holds()
	case tea.KeyPressMsg:
		if m.keyCapture() {
			return false
		}
		for _, act := range moveActions {
			if keyIs(msg, act) {
				return true
			}
		}
		return m.typing() && (msg.Text != "" || msg.Code == tea.KeyBackspace)
	}
	return false
}
