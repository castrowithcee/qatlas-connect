// Starting over with an empty vault, for a person who lost the passphrase and the recovery key: the question, the new
// passphrase, what is kept and what is missing, then the recovery key of the new vault.
package web

import (
	"context"
	"crypto/subtle"
	"net/http"
	"os"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

const (
	startOverPath           = "/vault/start-over"
	startOverPassphrasePath = startOverPath + "/passphrase"
	startOverGoOnPath       = startOverPath + "/continue"
)

// startOverState is how far the coupled browser is on that way. It is guarded by Server.mu.
type startOverState struct {
	// agreed is the one-time value a confirmed question puts into the passphrase form, "" while none is confirmed, and
	// about the vault it was asked about (see manage.VaultOnDisk).
	agreed, about string
	// count is how often this run started over: a proof given before does not cover the vault made since.
	count int
	// told waits for the person to read it, nil for nothing.
	told *startedOver
}

// startedOver is a finished start over that the person has not read yet. It holds the only copy of the new passphrase,
// which makes the recovery key afterwards.
type startedOver struct {
	done       manage.StartedOver
	passphrase string
	// consent names the credential of the consent that ended with the old vault, "" for none.
	consent string
}

// startOverData is the page of any of the steps. It never carries a typed passphrase back.
type startOverData struct {
	CSRF, Error, Notice string
	// Interrupted says that an earlier attempt was cut short, HasRecoveryKey that a key can still be tried.
	Interrupted, HasRecoveryKey bool
	Agreed                      string
	// The rest tells what a finished start over did.
	Folders, Credentials, PlainCopies, Warnings []string
	Consent                                     string
}

func (s *Server) canStartOver() bool { return s.svc != nil && s.svc.CanStartOver() == nil }

func (s *Server) startOverInterrupted() bool { return manage.StartOverInterrupted(s.vault) }

// startOverWaits reports whether a finished start over waits to be read, which every page of the coupled browser
// leads to until then.
func (s *Server) startOverWaits() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startOver.told != nil
}

func (s *Server) handleStartOver(w http.ResponseWriter, r *http.Request) {
	switch {
	case s.startOverWaits():
		s.renderStartedOver(w, "")
	case s.recoveryKeyWaits():
		s.redirect(w, r, recoveryKeyPath)
	case !s.canStartOver():
		s.redirect(w, r, "/")
	default:
		s.renderStartOverQuestion(w, startOverData{Notice: s.takeNotice(r)})
	}
}

// finishStartOverFirst reports, and leads to the question, that starting over was cut short, before a form makes the
// new vault: that would tell nothing of the earlier one.
func (s *Server) finishStartOverFirst(w http.ResponseWriter, r *http.Request) bool {
	if !s.startOverInterrupted() {
		return false
	}
	s.redirectWithNotice(w, r, startOverPath, "Nothing was saved. Finish starting over first, then enter it again.")
	return true
}

// StartedOverUnread returns, after the run ended, the folders and the unencrypted copies still there of a start over
// whose result nobody confirmed; ok is false without one.
func (s *Server) StartedOverUnread() (folders, copies []string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	told := s.startOver.told
	if told == nil || s.sessionSet {
		return nil, nil, false
	}
	for _, path := range told.done.PlainCopies {
		if _, err := os.Lstat(path); err == nil {
			copies = append(copies, path)
		}
	}
	return s.plainTexts(told.done.Folders), s.plainTexts(copies), true
}

// handleStartOverAgreed takes the answer to the question and asks for the new passphrase. It needs no admin approval,
// since nobody has the passphrase that would give one.
func (s *Server) handleStartOverAgreed(w http.ResponseWriter, r *http.Request) {
	if s.startOverWaits() || !s.canStartOver() {
		s.redirect(w, r, startOverPath)
		return
	}
	if r.PostFormValue("agree") != "1" {
		s.renderStartOverQuestion(w, startOverData{Error: "Nothing was changed. Tick the box if you want to start over."})
		return
	}
	agreed, err := randomToken()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	about := manage.VaultOnDisk(s.vault)
	s.mu.Lock()
	s.startOver.agreed, s.startOver.about = agreed, about
	s.mu.Unlock()
	s.renderStartOver(w, "start-over-passphrase", startOverData{Agreed: agreed})
}

// startOverAgreed reports whether value is the one the confirmed question gave out, for the vault that is there now:
// one made or opened in another window since is not the one the person agreed to lose.
func (s *Server) startOverAgreed(value string) bool {
	now := manage.VaultOnDisk(s.vault)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startOver.agreed != "" && subtle.ConstantTimeCompare([]byte(value), []byte(s.startOver.agreed)) == 1 &&
		s.startOver.about == now
}

// handleStartOverPassphrase starts over with the new passphrase, once for each confirmed question.
func (s *Server) handleStartOverPassphrase(w http.ResponseWriter, r *http.Request) {
	// Held until the result waits for its page, so a form sent twice finds it and no change falls in between.
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	agreed, passphrase := r.PostFormValue("agreed"), r.PostFormValue("passphrase")
	switch {
	case s.vault == nil || s.startOverWaits() || !s.startOverAgreed(agreed):
		s.redirect(w, r, startOverPath)
	case passphrase != r.PostFormValue("passphrase_confirm"):
		s.renderStartOver(w, "start-over-passphrase", startOverData{Agreed: agreed,
			Error: "The two passphrases did not match. Nothing was changed."})
	case passphrase == "":
		s.renderStartOver(w, "start-over-passphrase", startOverData{Agreed: agreed,
			Error: "Type a passphrase twice. Nothing was changed."})
	default:
		if err := s.runStartOver(passphrase); err != nil {
			s.renderStartOverQuestion(w, startOverData{Error: "Starting over did not work: " + s.plainText(err.Error())})
			return
		}
		s.redirect(w, r, startOverPath)
	}
}

// runStartOver sets the vault aside and makes the empty one. Whatever this run held of the old vault ends, also where
// that failed: its key, the admin approval and a consent that would store into it. Callers must hold s.writeMu.
func (s *Server) runStartOver(passphrase string) error {
	defer s.key.Begin()()
	done, err := s.svc.StartOver(context.Background(), passphrase)
	if err != nil && s.startOverInterrupted() {
		s.vault.Forget()
	}
	if err == nil {
		s.key.Unlocked()
	}
	s.mu.Lock()
	s.startOver.agreed = ""
	s.admin.End()
	var consent *pendingConsent
	if err == nil {
		s.startOver.count++
		consent, s.consent = s.consent, nil
		told := &startedOver{done: done, passphrase: passphrase}
		if consent != nil {
			told.consent = consent.credential
		}
		s.startOver.told = told
		s.grantAdminLocked(done.Proof)
	}
	s.mu.Unlock()
	if consent != nil {
		consent.consent.Close()
	}
	if err == nil {
		s.handOverNewVault()
	}
	return err
}

// handleStartOverGoOn makes the recovery key once the person read what is kept and what is missing. That gives the new
// passphrase again, with which the unencrypted copies the page named are deleted.
func (s *Server) handleStartOverGoOn(w http.ResponseWriter, r *http.Request) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	told := s.startOver.told
	read := told != nil && (len(told.done.PlainCopies) == 0 || r.PostFormValue("taken") == "1")
	if read {
		s.startOver.told = nil
	}
	s.mu.Unlock()
	switch {
	case told == nil:
		s.redirect(w, r, "/") // the form was sent twice; the overview leads to a recovery key that waits
	case !read:
		s.renderStartedOver(w, "Take out of the copies what you need, then tick the box.")
	default:
		answer := &heldAnswer{header: http.Header{}}
		s.redirect(answer, r, "/")
		s.showRecoveryKey(w, r, told.passphrase, answer)
	}
}

func (s *Server) renderStartOverQuestion(w http.ResponseWriter, data startOverData) {
	data.Interrupted = s.startOverInterrupted()
	data.HasRecoveryKey = !data.Interrupted && s.vault.HasRecoveryKey()
	s.renderStartOver(w, "start-over", data)
}

func (s *Server) renderStartedOver(w http.ResponseWriter, problem string) {
	s.mu.Lock()
	told := s.startOver.told
	s.mu.Unlock()
	if told == nil {
		told = &startedOver{}
	}
	data := startOverData{Error: problem, Folders: s.plainTexts(told.done.Folders), Credentials: s.plainTexts(told.done.Credentials),
		PlainCopies: s.plainTexts(told.done.PlainCopies), Consent: s.plainText(told.consent)}
	if told.done.Warning != "" {
		data.Warnings = s.plainTexts(strings.Split(told.done.Warning, "\n"))
	}
	s.renderStartOver(w, "started-over", data)
}

func (s *Server) renderStartOver(w http.ResponseWriter, page string, data startOverData) {
	s.mu.Lock()
	data.CSRF = s.csrf
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.credTmpl.ExecuteTemplate(w, page, data); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// plainText makes a path, a name or an error safe to show: known secrets are redacted, and control and invisible
// characters replaced. The template escapes the markup.
func (s *Server) plainText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return unicode.ReplacementChar
		}
		return r
	}, strings.ToValidUTF8(s.redact(text), string(unicode.ReplacementChar)))
}

func (s *Server) plainTexts(texts []string) []string {
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = s.plainText(text)
	}
	return out
}
