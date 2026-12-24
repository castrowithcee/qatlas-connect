package web

import (
	"net/http"
	"slices"
	"strings"
)

// noticeKey is the query key that carries the id of a waiting notice, never its text.
const noticeKey = "notice"

// maxNotices bounds the notices whose page was never opened. The oldest goes first.
const maxNotices = 32

// waitingNotice is a one-time hint for the page one save leads to. Its text never sits in the address bar,
// browser history, or a referrer.
type waitingNotice struct{ id, text string }

// redirectWithNotice is redirect for a save whose page shows text once, whatever other tabs load meanwhile.
func (s *Server) redirectWithNotice(w http.ResponseWriter, r *http.Request, target, text string) {
	if text != "" {
		id, err := randomToken()
		if err != nil {
			s.addRunNotice(text)
		} else {
			s.mu.Lock()
			if len(s.notices) == maxNotices {
				s.notices = slices.Delete(s.notices, 0, 1)
			}
			s.notices = append(s.notices, waitingNotice{id: id, text: text})
			s.mu.Unlock()
			separator := "?"
			if strings.Contains(target, "?") {
				separator = "&"
			}
			target += separator + noticeKey + "=" + id
		}
	}
	s.redirect(w, r, target)
}

// addRunNotice keeps text for the next page that shows hints, beside what already waits for it.
func (s *Server) addRunNotice(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pendingNotice = strings.TrimSpace(s.pendingNotice + " " + text)
}

// takeNotice returns what the page of r shows once: the notice r names, if it still waits, and what waits for
// any page.
func (s *Server) takeNotice(r *http.Request) string {
	id := r.URL.Query().Get(noticeKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	text := s.pendingNotice
	s.pendingNotice = ""
	if i := slices.IndexFunc(s.notices, func(n waitingNotice) bool { return n.id == id }); i >= 0 {
		text = strings.TrimSpace(s.notices[i].text + " " + text)
		s.notices = slices.Delete(s.notices, i, i+1)
	}
	return text
}
