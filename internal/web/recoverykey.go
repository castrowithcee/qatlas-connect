// The page that shows the recovery key of a vault this run just made, once, before anything else goes on.
package web

import (
	"bytes"
	"context"
	"net/http"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

const recoveryKeyPath = "/vault/recovery-key"

// waitingRecoveryKey is the recovery key on its way to the person. It holds the only copy, until the coupled
// browser confirms it was written down or the run ends.
type waitingRecoveryKey struct {
	// key is empty where none could be made; problem is why then, redacted.
	key     string
	problem string
	// answer is what the save that made the vault answered, which the confirmation leads to.
	answer *heldAnswer
}

// heldAnswer is the answer of a handler, held back until it is sent.
type heldAnswer struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (a *heldAnswer) Header() http.Header { return a.header }

func (a *heldAnswer) WriteHeader(code int) {
	if a.code == 0 {
		a.code = code
	}
}

func (a *heldAnswer) Write(b []byte) (int, error) {
	a.WriteHeader(http.StatusOK)
	return a.body.Write(b)
}

func (a *heldAnswer) send(w http.ResponseWriter) {
	for name, values := range a.header {
		w.Header()[name] = values
	}
	a.WriteHeader(http.StatusOK)
	w.WriteHeader(a.code)
	_, _ = w.Write(a.body.Bytes())
}

// recoveryKeyData is the recovery key page.
type recoveryKeyData struct {
	CSRF    string
	Key     string
	Problem string
	Error   string
}

// withNewVault runs save, which may make the vault with its first secret and the passphrase of the form r. The
// page of the new recovery key comes before the answer of save, also where save failed after it made the vault.
// Callers must hold s.writeMu.
func (s *Server) withNewVault(w http.ResponseWriter, r *http.Request, save func(http.ResponseWriter)) {
	first := manage.BeforeFirstSecret(s.vault)
	if !first.Expected() {
		save(w)
		return
	}
	if r.PostFormValue("vault_passphrase") != "" && s.finishStartOverFirst(w, r) {
		return
	}
	answer := &heldAnswer{header: http.Header{}}
	save(answer)
	made, needsKey := first.Made()
	if needsKey {
		passphrase, _ := vaultOfferFromForm(r)("")
		s.showRecoveryKey(w, r, passphrase, answer)
	} else {
		answer.send(w)
	}
	if made {
		s.handOverNewVault()
	}
}

// showRecoveryKey makes the recovery key of the vault this run just created with passphrase and leads to its
// page, whose confirmation goes on with answer. Callers must hold s.writeMu.
func (s *Server) showRecoveryKey(w http.ResponseWriter, r *http.Request, passphrase string, answer *heldAnswer) {
	if !s.makeRecoveryKey(passphrase, answer) {
		answer.send(w)
		return
	}
	s.redirect(w, r, recoveryKeyPath)
}

// makeRecoveryKey makes the recovery key and lets it wait for its page. The vault stays without one where that
// fails, and the page says so. It is false only in a run without a management service.
func (s *Server) makeRecoveryKey(passphrase string, answer *heldAnswer) bool {
	if s.svc == nil {
		return false
	}
	key, notice, err := s.svc.NewRecoveryKey(context.Background(), passphrase)
	waiting := &waitingRecoveryKey{key: key, answer: answer}
	if err != nil {
		waiting.key, waiting.problem = "", s.redact(err.Error())
	}
	if notice != "" {
		s.addRunNotice(notice)
	}
	s.mu.Lock()
	s.recoveryKey = waiting
	s.mu.Unlock()
	return true
}

// RecoveryKeyLost reports that the run ended while a recovery key waited for its confirmation, so the vault has
// one that perhaps nobody wrote down.
func (s *Server) RecoveryKeyLost() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A save in flight as the run ended may have made one since.
	return s.recoveryKeyLost || !s.sessionSet && s.recoveryKey != nil && s.recoveryKey.key != ""
}

// recoveryKeyWaits reports whether a recovery key waits for its confirmation, which every page of the coupled
// browser leads to until then.
func (s *Server) recoveryKeyWaits() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recoveryKey != nil
}

// waitingPage is the page the person has to answer before any other, "" for none.
func (s *Server) waitingPage() string {
	switch {
	case s.startOverWaits():
		return startOverPath
	case s.recoveryKeyWaits():
		return recoveryKeyPath
	}
	return ""
}

// withPage is withSession for a page, which waits behind the recovery key and what a start over has to tell.
func (s *Server) withPage(next http.HandlerFunc) http.HandlerFunc {
	return s.withSession(func(w http.ResponseWriter, r *http.Request) {
		if page := s.waitingPage(); page != "" {
			s.redirect(w, r, page)
			return
		}
		next(w, r)
	})
}

func (s *Server) handleRecoveryKey(w http.ResponseWriter, r *http.Request) {
	s.renderRecoveryKey(w, r, "")
}

func (s *Server) renderRecoveryKey(w http.ResponseWriter, r *http.Request, problem string) {
	s.mu.Lock()
	waiting := s.recoveryKey
	data := recoveryKeyData{CSRF: s.csrf, Error: problem}
	s.mu.Unlock()
	if waiting == nil {
		s.redirect(w, r, "/")
		return
	}
	data.Key, data.Problem = waiting.key, waiting.problem
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.credTmpl.ExecuteTemplate(w, "recovery-key", data); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// handleRecoveryKeyKept drops the key once the person confirmed it and goes on with the answer it held back. It
// needs no admin approval, which may have run out while the key was on the screen.
func (s *Server) handleRecoveryKeyKept(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	waiting := s.recoveryKey
	kept := waiting != nil && (waiting.key == "" || r.PostFormValue("kept") == "1")
	if kept {
		s.recoveryKey = nil
	}
	s.mu.Unlock()
	switch {
	case waiting == nil:
		s.redirect(w, r, "/")
	case !kept:
		s.renderRecoveryKey(w, r, "Write the key down, then tick the box.")
	default:
		waiting.answer.send(w)
	}
}

// recoveryKeyTemplates defines the recovery key page. The key stands in no form field, which a browser may keep.
var recoveryKeyTemplates = strings.TrimSpace(`
{{define "recovery-key"}}
{{template "layout-top" (page "Recovery key" "overview")}}
<h1>Recovery key</h1>
{{if .Error}}<p class="notice notice-error" role="alert">{{.Error}}</p>{{end}}
{{if .Key}}
<p>The vault is set up. Write this key down now. You see it only this once.</p>
<p><code id="recovery-key" translate="no">{{.Key}}</code></p>
<p>If you forget your passphrase, you set a new one with it in a terminal, in <code>qconnect tui</code> or with <code>qconnect vault passphrase --recovery-key</code>.</p>
<p>Keep it outside this device, for example on paper or in a password manager on another device. Whoever has it and the files of the vault can read everything in it.</p>
{{else}}
<p class="notice notice-error" role="alert">The vault is set up, and everything in it is fine, but making its recovery key failed: {{.Problem}}</p>
<p>With a recovery key you set a new passphrase if you forget yours. Make one later in a terminal, in the vault settings of <code>qconnect tui</code> or with <code>qconnect vault recovery-key create</code>.</p>
{{end}}
<form method="post" action="{{path "` + recoveryKeyPath + `"}}">
<input type="hidden" name="csrf" value="{{.CSRF}}">
{{if .Key}}<div class="choice"><input id="kept" type="checkbox" name="kept" value="1" autocomplete="off" required> <label for="kept">I have written the key down</label></div>{{end}}
<button type="submit">Continue</button>
</form>
<script src="{{path "/static/js/recovery-key.js"}}" defer></script>
{{template "layout-bottom"}}
{{end}}
`)
