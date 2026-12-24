package tui

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/manage/managetest"
)

// startAdmin starts the admin session of m as a right passphrase does.
func startAdmin(t testing.TB, m *Model) {
	t.Helper()
	m.startAdminSession(managetest.Proof(t))
}

// grantAdmin starts it for timeout, whatever the vault's settings say.
func grantAdmin(t testing.TB, m *Model, timeout time.Duration) {
	t.Helper()
	m.admin.Grant(managetest.Proof(t), timeout)
}
