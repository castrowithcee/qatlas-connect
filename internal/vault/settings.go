package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// settingsFile holds the vault's own settings, kept apart from secrets.age and tokens.age. It exists only
// while the vault is encrypted and only once a setting was changed; a missing file means every default.
const settingsFile = "settings.age"

// settingsSchemaVersion is the version of the JSON document settings.age is written with. Version 1 held
// only the update behaviour and still reads.
const settingsSchemaVersion = 2

// keepUnlockedSchemaVersion is the version written while the vault is kept unlocked, and only then: a release
// that does not know the setting reads every other setting of a vault that is not kept unlocked.
const keepUnlockedSchemaVersion = 3

// proxySchemaVersion is the version written while one of the proxy settings is used, and only then, for the same
// reason.
const proxySchemaVersion = 4

// keepUnlockedIdle is the idle time of a vault process while the vault is kept unlocked: the kit needs a
// positive one, and this one never ends.
const keepUnlockedIdle = 100 * 365 * 24 * time.Hour

// settingsMACLabel is the HKDF context the key that authenticates settings.age is derived with. Like
// tokens.age it is encrypted to the public recipient, so a check value keyed from the private key is what
// only the vault itself can write. The label differs from the one of tokens and logs, so none of the three
// keys can stand in for another. The schema version is part of the authenticated input, so every schema
// shares the label without one's check value standing in for another's.
const settingsMACLabel = "qatlas-connect vault settings v1"

// Defaults of the vault settings, used while settings.age does not exist.
const (
	DefaultIdleTimeout   = 12 * time.Hour
	DefaultAdminTimeout  = 10 * time.Minute
	DefaultRetentionDays = 90
)

// Settings are the vault's own settings, authenticated as a whole in settings.age.
type Settings struct {
	// Update is what 'qconnect update' does with an unlocked vault process.
	Update UpdateBehaviour
	// IdleTimeout is the idle time after which the vault locks itself. It is positive.
	IdleTimeout time.Duration
	// AdminTimeout is how long a proven passphrase authorises managing actions. Zero asks for the
	// passphrase on every managing action.
	AdminTimeout time.Duration
	// RetentionDays is how many days of log history are kept. Zero means never truncate and occurs only in
	// SafeSettings: it is never a valid value to store and never means "use the default".
	RetentionDays int
	// MaxUnlock is the longest the vault stays unlocked, counted from the unlock and independent of calls.
	// Zero means off, the default and the safe value; no limit is invented.
	MaxUnlock time.Duration
	// KeepUnlocked lets the vault open with its machine key where no vault process holds it, so it stays
	// unlocked across restarts until it is locked. Idle time and maximum unlock then do not apply.
	KeepUnlocked bool
	// Proxy is the address of the person's own proxy, "" for none. It may carry a password: show it only as
	// ShownProxy.
	Proxy string
	// ProxyExceptions names the addresses Proxy is not used for, written like NO_PROXY. Empty without Proxy.
	ProxyExceptions string
	// EnvironmentProxy lets calls use the proxy the environment names. False, the default and the safe value,
	// keeps that protection on. It excludes Proxy.
	EnvironmentProxy bool
}

// Limits are the idle time and the maximum unlock time in force: neither applies while the vault is kept
// unlocked.
func (s Settings) Limits() (idle, maxUnlock time.Duration) {
	if s.KeepUnlocked {
		return keepUnlockedIdle, 0
	}
	return s.IdleTimeout, s.MaxUnlock
}

// DefaultSettings are the settings of a vault without settings.age.
func DefaultSettings() Settings {
	return Settings{
		Update: UpdateHandover, IdleTimeout: DefaultIdleTimeout,
		AdminTimeout: DefaultAdminTimeout, RetentionDays: DefaultRetentionDays,
	}
}

// SafeSettings are the settings in force while settings.age cannot be trusted: updates lock the vault,
// the idle timeout is the default, every managing action asks for the passphrase and no log is truncated.
func SafeSettings() Settings {
	return Settings{Update: UpdateLock, IdleTimeout: DefaultIdleTimeout}
}

// Validate reports why s cannot be stored. There is no upper or lower bound beyond the sign.
func (s Settings) Validate() error {
	if _, err := ParseUpdateBehaviour(string(s.Update)); err != nil {
		return err
	}
	if s.IdleTimeout <= 0 {
		return errors.New("the idle timeout must be positive")
	}
	if s.AdminTimeout < 0 {
		return errors.New("the admin session timeout must not be negative")
	}
	if s.RetentionDays <= 0 {
		return errors.New("the log retention must be a positive number of days")
	}
	if s.MaxUnlock < 0 {
		return errors.New("the maximum unlock duration must not be negative")
	}
	return s.validateProxy()
}

// UpdateBehaviour says what 'qconnect update' does with a vault process that holds the vault unlocked.
type UpdateBehaviour string

const (
	// UpdateHandover hands the unlocked vault over to the new program.
	UpdateHandover UpdateBehaviour = "handover"
	// UpdateLock locks the vault, the way an update always did.
	UpdateLock UpdateBehaviour = "lock"
)

// ErrSettingsUntrusted reports a settings.age the vault cannot trust: it cannot be decrypted, its check
// value does not match, or its schema or content is unknown. The settings then read as SafeSettings. It never
// carries any of the file's content.
var ErrSettingsUntrusted = errors.New("settings.age was not written by this vault or is not understood; " +
	"the safe settings apply: updates lock the vault, managing actions ask for the passphrase and no log is truncated")

// ParseUpdateBehaviour reads text as an UpdateBehaviour.
func ParseUpdateBehaviour(text string) (UpdateBehaviour, error) {
	switch b := UpdateBehaviour(text); b {
	case UpdateHandover, UpdateLock:
		return b, nil
	}
	return "", fmt.Errorf("the update behaviour is %q or %q", UpdateHandover, UpdateLock)
}

// settingsDocument is the JSON shape settings.age holds. MAC is the check value of every other field.
// Schema 1 has only UpdateHandover, schema 2 and 3 everything but the proxy settings, schema 2 also without
// KeepUnlocked.
type settingsDocument struct {
	Schema         int    `json:"schema"`
	UpdateHandover string `json:"update_handover"`
	IdleTimeoutNS  int64  `json:"idle_timeout_ns"`
	AdminTimeoutNS int64  `json:"admin_timeout_ns"`
	RetentionDays  int    `json:"retention_days"`
	MaxUnlockNS    int64  `json:"max_unlock_ns"`
	KeepUnlocked   bool   `json:"keep_unlocked,omitempty"`

	Proxy            string `json:"proxy,omitempty"`
	ProxyExceptions  string `json:"proxy_exceptions,omitempty"`
	EnvironmentProxy bool   `json:"environment_proxy,omitempty"`

	MAC string `json:"mac"`
}

// settingsMACInput is the input of the check value of a document: the schema version and its fields, one per
// line in fixed order with numbers in decimal and free text quoted, so it cannot forge a line. Schema 1 is the
// version and the behaviour. Callers pass only a behaviour that parses, so it holds no line break. An unknown
// schema has no input.
func settingsMACInput(doc settingsDocument) ([]byte, bool) {
	switch doc.Schema {
	case 1:
		return fmt.Appendf(nil, "1\n%s", doc.UpdateHandover), true
	case 2:
		return fmt.Appendf(nil, "2\n%s\n%d\n%d\n%d\n%d", doc.UpdateHandover, doc.IdleTimeoutNS, doc.AdminTimeoutNS,
			doc.RetentionDays, doc.MaxUnlockNS), true
	case 3:
		return fmt.Appendf(nil, "3\n%s\n%d\n%d\n%d\n%d\n%t", doc.UpdateHandover, doc.IdleTimeoutNS, doc.AdminTimeoutNS,
			doc.RetentionDays, doc.MaxUnlockNS, doc.KeepUnlocked), true
	case 4:
		return fmt.Appendf(nil, "4\n%s\n%d\n%d\n%d\n%d\n%t\n%q\n%q\n%t", doc.UpdateHandover, doc.IdleTimeoutNS,
			doc.AdminTimeoutNS, doc.RetentionDays, doc.MaxUnlockNS, doc.KeepUnlocked, doc.Proxy, doc.ProxyExceptions,
			doc.EnvironmentProxy), true
	}
	return nil, false
}

// settingsMACValid checks the document's check value under label in constant time. One of the key the vault
// had before it moved to a hybrid key counts until the settings are written anew.
func settingsMACValid(key *kitvault.Key, doc settingsDocument, label string) bool {
	input, ok := settingsMACInput(doc)
	return ok && kitvault.VerifyMACWithOptions(key, label, input, doc.MAC, kitvault.AllowPreviousKey()) == nil
}

// ReadSettings returns the settings of the encrypted vault in dir, the vault directory itself as Dir
// reports it, read fresh from settings.age with key, its own private key, the way a vault process holds
// it. A missing file is DefaultSettings. A schema 1 file keeps its update behaviour and has the defaults
// for the rest. A file that cannot be decrypted, fails its check value, or has an unknown schema or an
// invalid value reads as SafeSettings with ErrSettingsUntrusted, so the caller can warn and still act on
// the safe values; a file that cannot be read for another reason does the same. Without a key the safe
// settings come with ErrNotUnlocked.
func ReadSettings(dir string, key *kitvault.Key) (Settings, error) {
	settings, _, err := readSettings(dir, key, settingsMACLabel)
	return settings, err
}

// readSettings is ReadSettings of a file authenticated under label that also returns the schema of the trusted
// file it read: 0 for a missing file and for any result that is not trusted.
func readSettings(dir string, key *kitvault.Key, label string) (Settings, int, error) {
	if key == nil {
		return SafeSettings(), 0, ErrNotUnlocked
	}
	// The sealed file is read with the key alone, so a damaged secrets document leaves the settings readable,
	// and so does a missing recipient file: the check value below establishes that the vault wrote them.
	plain, err := kitvault.ReadSealedWithIdentityOptions(options(dir), key, settingsFile,
		kitvault.AllowMissingRecipient())
	if err != nil {
		if isNotExist(err) {
			return DefaultSettings(), 0, nil
		}
		return SafeSettings(), 0, ErrSettingsUntrusted
	}
	defer clear(plain)
	var doc settingsDocument
	if err := json.Unmarshal(plain, &doc); err != nil {
		return SafeSettings(), 0, ErrSettingsUntrusted
	}
	behaviour, err := ParseUpdateBehaviour(doc.UpdateHandover)
	if err != nil {
		return SafeSettings(), 0, ErrSettingsUntrusted
	}
	if !settingsMACValid(key, doc, label) {
		return SafeSettings(), 0, ErrSettingsUntrusted
	}
	if doc.Schema == 1 {
		settings := DefaultSettings()
		settings.Update = behaviour
		return settings, 1, nil
	}
	settings := Settings{
		Update: behaviour, IdleTimeout: time.Duration(doc.IdleTimeoutNS),
		AdminTimeout: time.Duration(doc.AdminTimeoutNS), RetentionDays: doc.RetentionDays,
		MaxUnlock: time.Duration(doc.MaxUnlockNS), KeepUnlocked: doc.Schema >= keepUnlockedSchemaVersion && doc.KeepUnlocked,
	}
	// Only schema 4 covers the proxy settings with its check value.
	if doc.Schema == proxySchemaVersion {
		settings.Proxy, settings.ProxyExceptions = doc.Proxy, doc.ProxyExceptions
		settings.EnvironmentProxy = doc.EnvironmentProxy
	}
	if settings.Validate() != nil {
		return SafeSettings(), 0, ErrSettingsUntrusted
	}
	return settings, doc.Schema, nil
}

// SettingsCurrent reports whether the vault unlocked in this process holds a trusted settings.age in the
// current schema, the one that carries the idle time, the admin session time, the log retention and the
// maximum unlock duration, with or without keeping the vault unlocked. A missing file and a schema 1 file
// are not current. A file that is not trusted
// fails with ErrSettingsUntrusted; without an unlocked vault the error is that of Settings.
func (v *Vault) SettingsCurrent() (bool, error) {
	key, err := v.identity()
	if err != nil {
		return false, err
	}
	_, schema, err := readSettings(v.dir, key, settingsMACLabel)
	return schema >= settingsSchemaVersion, err
}

// Settings returns the settings of the vault unlocked in this process, with the semantics of ReadSettings.
// It fails with ErrNotUnlocked or ErrNotEncrypted where there is nothing to read.
func (v *Vault) Settings() (Settings, error) {
	key, err := v.identity()
	if err != nil {
		return SafeSettings(), err
	}
	return ReadSettings(v.dir, key)
}

// EffectiveSettings are the settings in force for v, the one place that maps a vault's state to them: the
// vault unlocked in this process reads settings.age (untrusted: SafeSettings with ErrSettingsUntrusted for
// the caller to warn about), a locked vault has no key to read it with and so has SafeSettings, and an
// unencrypted, absent or nil vault has DefaultSettings. A state that cannot be determined reads as
// SafeSettings with that error. The settings are never taken from the configuration file.
func EffectiveSettings(v *Vault) (Settings, error) {
	if v == nil {
		return DefaultSettings(), nil
	}
	state, err := v.State()
	if err != nil {
		return SafeSettings(), err
	}
	switch state {
	case StateUnlocked:
		return v.Settings()
	case StateLocked:
		return SafeSettings(), nil
	}
	return DefaultSettings(), nil
}

// SetSettings writes settings to settings.age of the vault unlocked in this process, authenticated for this
// vault. Whether the caller proved the passphrase is the caller's to check, except for keeping the vault
// unlocked: that is turned on only after a person gave the passphrase in this process. A change of it gives
// the vault a machine key or takes it away.
//
// Every setting is replaced, a change another process made meanwhile included; ChangeSettings keeps it.
func (v *Vault) SetSettings(settings Settings) error {
	return v.changeSettings(func(Settings, bool) Settings { return settings })
}

// ChangeSettings is SetSettings of the settings in which next differs from base, the settings a person was
// shown. The others stay as they are in the vault now. An untrusted settings.age is replaced by next whole.
func (v *Vault) ChangeSettings(base, next Settings) error {
	return v.changeSettings(func(current Settings, trusted bool) Settings {
		if !trusted {
			return next
		}
		return current.changed(base, next)
	})
}

// changed returns s with the settings in which next differs from base.
func (s Settings) changed(base, next Settings) Settings {
	if next.Update != base.Update {
		s.Update = next.Update
	}
	if next.IdleTimeout != base.IdleTimeout {
		s.IdleTimeout = next.IdleTimeout
	}
	if next.AdminTimeout != base.AdminTimeout {
		s.AdminTimeout = next.AdminTimeout
	}
	if next.RetentionDays != base.RetentionDays {
		s.RetentionDays = next.RetentionDays
	}
	if next.MaxUnlock != base.MaxUnlock {
		s.MaxUnlock = next.MaxUnlock
	}
	if next.KeepUnlocked != base.KeepUnlocked {
		s.KeepUnlocked = next.KeepUnlocked
	}
	if next.Proxy != base.Proxy {
		s.Proxy = next.Proxy
	}
	if next.ProxyExceptions != base.ProxyExceptions {
		s.ProxyExceptions = next.ProxyExceptions
	}
	if next.EnvironmentProxy != base.EnvironmentProxy {
		s.EnvironmentProxy = next.EnvironmentProxy
	}
	return s
}

// changeSettings writes what change makes of the settings as they are in settings.age now, or of SafeSettings
// where that is not trusted. No other change of them runs until it returns.
func (v *Vault) changeSettings(change func(current Settings, trusted bool) Settings) error {
	key, err := v.identity()
	if err != nil {
		return err
	}
	unlock, err := v.lockApprovals()
	if err != nil {
		return err
	}
	defer unlock()
	// Nothing is sealed for a key that is gone, such as that of a vault another process started over.
	if err := v.refresh(); err != nil {
		return err
	}
	before, readErr := ReadSettings(v.dir, key)
	settings := change(before, readErr == nil)
	if err := settings.Validate(); err != nil {
		return err
	}
	if settings.KeepUnlocked && !before.KeepUnlocked && v.adminProof() == (kitapproval.Admin{}) {
		return ErrKeepUnlockedNeedsPassphrase
	}
	if err := v.sealSettings(key, documentOf(settings)); err != nil {
		return err
	}
	if settings.KeepUnlocked != before.KeepUnlocked {
		return v.syncMachineKey(settings.KeepUnlocked)
	}
	return nil
}

// documentOf returns settings as settings.age holds them, without a check value; the schema stays the one
// earlier releases read unless a setting they do not know is used.
func documentOf(settings Settings) settingsDocument {
	doc := settingsDocument{
		Schema: settingsSchemaVersion, UpdateHandover: string(settings.Update),
		IdleTimeoutNS: int64(settings.IdleTimeout), AdminTimeoutNS: int64(settings.AdminTimeout),
		RetentionDays: settings.RetentionDays, MaxUnlockNS: int64(settings.MaxUnlock),
	}
	if settings.KeepUnlocked {
		doc.Schema, doc.KeepUnlocked = keepUnlockedSchemaVersion, true
	}
	if settings.Proxy != "" || settings.ProxyExceptions != "" || settings.EnvironmentProxy {
		doc.Schema, doc.Proxy, doc.ProxyExceptions = proxySchemaVersion, settings.Proxy, settings.ProxyExceptions
		doc.EnvironmentProxy = settings.EnvironmentProxy
	}
	return doc
}

// sealSettings writes doc to settings.age, authenticated for this vault.
func (v *Vault) sealSettings(key *kitvault.Key, doc settingsDocument) error {
	input, _ := settingsMACInput(doc)
	mac, err := kitvault.MAC(key, settingsMACLabel, input)
	if err != nil {
		return err
	}
	doc.MAC = mac
	plain, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("cannot encode %s: %w", filepath.Join(v.dir, settingsFile), err)
	}
	defer clear(plain)
	return v.kv.WriteSealed(settingsFile, plain)
}

// ReadUpdateBehaviour returns the update behaviour of ReadSettings.
func ReadUpdateBehaviour(dir string, key *kitvault.Key) (UpdateBehaviour, error) {
	settings, err := ReadSettings(dir, key)
	return settings.Update, err
}

// UpdateBehaviour returns the update behaviour of Settings.
func (v *Vault) UpdateBehaviour() (UpdateBehaviour, error) {
	settings, err := v.Settings()
	return settings.Update, err
}

// SetUpdateBehaviour changes only the update behaviour. The other settings stay as they are; while
// settings.age is untrusted they start from the defaults, so the file is replaced by a trusted one.
func (v *Vault) SetUpdateBehaviour(behaviour UpdateBehaviour) error {
	if _, err := ParseUpdateBehaviour(string(behaviour)); err != nil {
		return err
	}
	return v.changeSettings(func(settings Settings, trusted bool) Settings {
		if !trusted {
			settings = DefaultSettings()
		}
		settings.Update = behaviour
		return settings
	})
}

// FormatTimeout writes d as a compact Go duration such as 12h, 10m or 0s: the trailing zero units
// time.Duration.String adds are left out, and ParseDuration reads the result back.
func FormatTimeout(d time.Duration) string {
	s := d.String()
	if len(s) > 2 && s[len(s)-2:] == "0s" && d%time.Minute == 0 {
		s = s[:len(s)-2]
	}
	if len(s) > 2 && s[len(s)-2:] == "0m" && d%time.Hour == 0 {
		s = s[:len(s)-2]
	}
	return s
}
