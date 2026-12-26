package tui

import (
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

const (
	proxyLabel            = "proxy"
	proxyExceptionsLabel  = "proxy exceptions"
	environmentProxyLabel = "environment proxy"
	environmentProxyOn    = "on"
	environmentProxyOff   = "off"
)

// proxyLabels are the labels of the proxy rows of the vault form, none where this system has no such settings.
func proxyLabels() []string {
	if !config.VaultProxyApplies() {
		return nil
	}
	return []string{proxyLabel, proxyExceptionsLabel, environmentProxyLabel}
}

// proxyFields are the editable proxy rows. A password of the stored address is shown masked.
func proxyFields(settings shownSettings) []field {
	if !config.VaultProxyApplies() {
		return nil
	}
	environment := environmentProxyOff
	if settings.EnvironmentProxy {
		environment = environmentProxyOn
	}
	return []field{
		textField(proxyLabel, settings.ShownProxy(), false).withHint(tr(tVaultProxyHint)).withDetail(tr(tVaultProxyDetail)),
		textField(proxyExceptionsLabel, settings.ProxyExceptions, false).
			withHint(tr(tVaultProxyExceptionsHint)).withDetail(tr(tVaultProxyExceptionsDetail)),
		choiceField(environmentProxyLabel, []string{environmentProxyOff, environmentProxyOn}, environment).
			withHint(tr(tVaultEnvironmentProxyHint)).withDetail(tr(tVaultEnvironmentProxyDetail)),
	}
}

// readProxyFields takes the proxy rows into next. A row left as it was shown keeps the stored value, so the
// mask of a password is never stored in its place.
func (m *Model) readProxyFields(shown shownSettings, next *shownSettings) {
	if m.field(proxyLabel) == nil {
		return
	}
	address := strings.TrimSpace(m.fieldValue(proxyLabel))
	if address != oneLine(shown.ShownProxy()) {
		next.Proxy = address
	}
	if exceptions := m.fieldValue(proxyExceptionsLabel); exceptions != oneLine(shown.ProxyExceptions) {
		next.ProxyExceptions = strings.TrimSpace(exceptions)
	}
	next.EnvironmentProxy = m.fieldValue(environmentProxyLabel) == environmentProxyOn
}
