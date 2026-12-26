// The first start without a vault: a short introduction, the new passphrase, its recovery key, then the guided
// setup.
package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

const firstVaultPath = "/vault/new"

// firstVaultData is the first vault page. It never carries a typed passphrase back.
type firstVaultData struct {
	CSRF   string
	Error  string
	Exists bool
}

// takeFirstVaultOffer reports, once per coupled session, that the start page may still lead to the first
// vault page, so that leaving it for later does not redirect again.
func (s *Server) takeFirstVaultOffer() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	offer := s.offerFirstVault
	s.offerFirstVault = false
	return offer
}

func (s *Server) handleFirstVaultForm(w http.ResponseWriter, r *http.Request) {
	s.takeFirstVaultOffer()
	if s.startOverInterrupted() {
		// The new vault is still to be made, and the person is told where the old one went.
		s.redirect(w, r, startOverPath)
		return
	}
	if !manage.VaultMissing(s.vault) {
		s.redirect(w, r, "/")
		return
	}
	s.renderFirstVault(w, firstVaultData{})
}

// handleCreateFirstVault makes the vault, opens the admin approval with the passphrase just chosen and leads to
// the recovery key. It needs no admin approval, since there is no passphrase yet to prove one with.
func (s *Server) handleCreateFirstVault(w http.ResponseWriter, r *http.Request) {
	passphrase := r.PostFormValue("passphrase")
	if passphrase != r.PostFormValue("passphrase_confirm") {
		s.renderFirstVault(w, firstVaultData{Error: "The two passphrases did not match. No vault was set up."})
		return
	}
	// Held until the key waits for its page, so a form sent twice finds it.
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.finishStartOverFirst(w, r) {
		return
	}
	switch err := s.createFirstVault(passphrase); {
	case errors.Is(err, manage.ErrEmptyPassphrase):
		s.renderFirstVault(w, firstVaultData{Error: "Type a passphrase twice. No vault was set up."})
	case errors.Is(err, manage.ErrVaultExists) && s.recoveryKeyWaits():
		s.redirect(w, r, recoveryKeyPath) // the form was sent twice
	case errors.Is(err, manage.ErrVaultExists):
		s.renderFirstVault(w, firstVaultData{Exists: true})
	case err != nil:
		s.renderFirstVault(w, firstVaultData{Error: "The vault could not be set up: " + s.redact(err.Error())})
	default:
		target := "/connections/new"
		if s.grantAdmin(passphrase) != nil {
			target = "/" // the overview asks for the passphrase again
		}
		answer := &heldAnswer{header: http.Header{}}
		s.redirect(answer, r, target)
		s.showRecoveryKey(w, r, passphrase, answer)
	}
}

// createFirstVault makes the vault and hands it to a vault process. Callers must hold s.writeMu.
func (s *Server) createFirstVault(passphrase string) error {
	defer s.key.Begin()()
	if _, err := manage.CreateVault(s.vault, passphrase); err != nil {
		return err
	}
	s.handOverNewVault()
	return nil
}

// handOverNewVault hands the vault this run just created to a vault process. A process that does not start is
// only a warning of the next page that shows hints. Callers must hold s.writeMu.
func (s *Server) handOverNewVault() {
	if s.svc == nil {
		return
	}
	if warning := s.svc.HandOverNewVault(context.Background()); warning != "" {
		s.addRunNotice(warning)
	}
}

func (s *Server) renderFirstVault(w http.ResponseWriter, data firstVaultData) {
	s.mu.Lock()
	data.CSRF = s.csrf
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.credTmpl.ExecuteTemplate(w, "firstvault", data); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

const firstVaultTemplates = `
{{define "firstvault"}}
{{template "layout-top" (page "Set up the vault" "overview")}}
<h1>Welcome: set up the vault</h1>
{{if .Exists}}
<p class="notice notice-error" role="alert">A vault already exists, so this passphrase was not set.</p>
<p class="actions"><a href="{{path "/"}}">Go to the overview</a></p>
{{else}}
{{if .Error}}<p class="notice notice-error" role="alert">{{.Error}}</p>{{end}}
<p>The vault keeps your logins, such as passwords and keys, encrypted on this device. A passphrase that you choose now protects it. After that you get a recovery key, with which you can replace a forgotten passphrase.</p>
<p>If you lose both, you can no longer get at the contents. You then start with an empty vault and enter your logins again. What you no longer have, you must have issued anew by its service.</p>
<form method="post" action="{{path "` + firstVaultPath + `"}}">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="field">
<label for="passphrase">New passphrase</label>
<input id="passphrase" type="password" name="passphrase" autocomplete="new-password">
</div>
<div class="field">
<label for="passphrase-confirm">Confirm</label>
<input id="passphrase-confirm" type="password" name="passphrase_confirm" autocomplete="new-password">
</div>
<button type="submit">Set up the vault</button>
</form>
<p class="actions"><a href="{{path "/"}}">Later</a></p>
{{end}}
{{template "layout-bottom"}}
{{end}}
`
