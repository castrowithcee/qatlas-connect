package web

import (
	"html/template"
	"net/http"
	"strings"
)

// Cookies do not tell ports apart, so every page of a run lives below a random path of its own and the
// session cookie is scoped to it. Only the redirect address of a consent is outside it. Nothing answered
// outside the path may name it, so routes, redirects and links take it from here.

// newRunPath returns a fresh path, random on its own so that it says nothing about any other value.
func newRunPath() (string, error) {
	value, err := randomToken()
	return "/" + value, err
}

// path places the parts, joined, below this run's path. Templates call it for every link of this interface.
func (s *Server) path(parts ...string) string { return s.base + strings.Join(parts, "") }

func (s *Server) templateFuncs() template.FuncMap { return template.FuncMap{"path": s.path} }

// redirect answers a form with a see-other to target below this run's path.
func (s *Server) redirect(w http.ResponseWriter, r *http.Request, target string) {
	http.Redirect(w, r, s.path(target), http.StatusSeeOther)
}

// belowRunPath serves pages below this run's path and the consent return at its fixed address.
func (s *Server) belowRunPath(pages http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(s.base+"/", http.StripPrefix(s.base, pages))
	// The provider sends the browser back here without the session cookie; see handleConsentReturn.
	mux.HandleFunc("GET "+consentReturnPath, s.handleConsentReturn)
	return mux
}
