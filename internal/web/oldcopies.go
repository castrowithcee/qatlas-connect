package web

import (
	"fmt"
	"net/http"
)

// removePlainCopies lets the management core delete the unencrypted vault copies once the passphrase was set
// or given, and adds what it did to the notice of the next page.
func (s *Server) removePlainCopies() {
	if s.svc == nil {
		return
	}
	cleanup := s.svc.RemovePlainCopies()
	var text string
	if cleanup.Deleted > 0 {
		text = deletedCopiesText(cleanup.Deleted)
	}
	if cleanup.Warning != "" {
		text = withWarning(text, cleanup.Warning)
	}
	if text == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pendingNotice != "" {
		text = s.pendingNotice + " " + text
	}
	s.pendingNotice = text
}

func deletedCopiesText(deleted int) string {
	return fmt.Sprintf("Old copies of the vault deleted from backups/: %d.", deleted)
}

// withVaultRule applies the vault key rules before any request is served.
func (s *Server) withVaultRule(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.enforceVaultRule(r.Context())
		next.ServeHTTP(w, r)
		s.removePlainCopies()
	})
}
