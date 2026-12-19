package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The CA certificates of a service are shown, set and removed on one page of their own. Saving writes the
// configuration only: the connections of the service stay open until a person approves them.

// maxServiceCertsBytes bounds the body of the certificates page: the largest text a service may hold, each byte
// of which a form may send as three, and the other fields.
const maxServiceCertsBytes = 3*config.MaxCACertificatesSize + maxAdminFormBytes

// serviceCertsData is what the certificates page renders.
type serviceCertsData struct {
	Name, CfgVer, CSRF, Notice, Error string
	Certs                             []config.CACertificate
}

// serviceMux is the router of the server, with the routes of the service pages in place.
func (s *Server) serviceMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /services/{name}/certificates", s.withSession(s.handleServiceCerts))
	mux.HandleFunc("POST /services/{name}/certificates", s.withAdminGuardOf(maxServiceCertsBytes, s.handleSetServiceCerts))
	return mux
}

func (s *Server) handleServiceCerts(w http.ResponseWriter, r *http.Request) {
	if !s.credentialsReady(w) {
		return
	}
	s.renderServiceCerts(w, r.PathValue("name"), s.takeNotice(), "")
}

// renderServiceCerts draws the page of service name with the notice and error given.
func (s *Server) renderServiceCerts(w http.ResponseWriter, name, notice, errText string) {
	cfg, rev, err := s.svc.Load()
	if err != nil {
		http.Error(w, s.redact(err.Error()), http.StatusInternalServerError)
		return
	}
	service, ok := cfg.Services[name]
	if !ok {
		http.Error(w, "unknown service", http.StatusNotFound)
		return
	}
	data := serviceCertsData{Name: name, CfgVer: string(rev), CSRF: s.csrfValue(), Notice: notice, Error: errText}
	if certs, err := config.DescribeCACertificates(service.CACertificates); err == nil {
		data.Certs = certs
	} else {
		data.Error = s.redact("the certificates of this service " + err.Error())
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.credTmpl.ExecuteTemplate(w, "service-certs", data); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// handleSetServiceCerts sets the certificates to the text of "pem", or removes them for the "remove" button. It
// never approves anything.
func (s *Server) handleSetServiceCerts(w http.ResponseWriter, r *http.Request) {
	if !s.credentialsReady(w) {
		return
	}
	name := r.PathValue("name")
	cfg, rev, err := s.svc.Load()
	if err != nil {
		http.Error(w, s.redact(err.Error()), http.StatusInternalServerError)
		return
	}
	if _, ok := cfg.Services[name]; !ok {
		http.Error(w, "unknown service", http.StatusNotFound)
		return
	}
	if string(rev) != r.PostFormValue("cfgver") {
		s.renderServiceCerts(w, name, "", errConfigChanged)
		return
	}
	// A browser sends every line break of a text area as CR LF.
	pem := strings.ReplaceAll(r.PostFormValue("pem"), "\r\n", "\n")
	if r.PostFormValue("remove") != "" {
		pem = ""
	}
	saved, err := s.svc.SetServiceCertificates(cfg, rev, name, pem)
	if err != nil {
		var refused *manage.RefusedCertificatesError
		if errors.As(err, &refused) {
			s.renderServiceCerts(w, name, "", s.redact(err.Error()))
			return
		}
		s.renderServiceCerts(w, name, "", s.saveFailure(err))
		return
	}
	s.setNotice(withWarning(serviceCertsNotice(saved), saved.Warning))
	http.Redirect(w, r, "/services/"+url.PathEscape(name)+"/certificates", http.StatusSeeOther)
}

// serviceCertsNotice says what a saved certificate change means for the approvals of the service's connections.
func serviceCertsNotice(saved manage.ServiceCertsSaved) string {
	switch saved.Check {
	case manage.ReleaseOpen:
		return "saved. These connections wait for approval: " + strings.Join(saved.Open, ", ") +
			"; approve them with `qconnect vault approve` or in the TUI's Approvals section"
	case manage.ReleaseLocked, manage.ReleaseCheckFailed:
		return "saved. The vault could not be checked, so whether connections wait for approval is not known"
	}
	return "saved"
}

// serviceCertsTemplates defines the certificates page.
const serviceCertsTemplates = `
{{define "service-certs"}}
{{template "layout-top" (page "Certificates" "")}}
<h1>Certificates of {{.Name}}</h1>
<p>Extra CA certificates trusted for the address of this service, besides the operating system's. A connection that reads a secret from the encrypted vault trusts nothing else. Setting, changing or removing them needs a new approval of the service's connections.</p>
<p>For a device of your own you need no certificate text: test its connection in <code>qconnect tui</code>, which reads the certificate and asks whether the device is yours.</p>
{{if .Notice}}<p class="notice notice-ok" role="status">{{.Notice}}</p>{{end}}
{{if .Error}}<p class="notice notice-error" role="alert">{{.Error}}</p>{{end}}
<section class="section" aria-labelledby="certs-heading">
<h2 id="certs-heading">Trusted certificates</h2>
{{if .Certs}}
<div class="table-wrap" role="region" aria-labelledby="certs-heading" tabindex="0">
<table>
<thead><tr><th scope="col">Subject</th><th scope="col">Issuer</th><th scope="col">Expires</th><th scope="col">SHA-256</th></tr></thead>
<tbody>
{{range .Certs}}<tr><td>{{.Subject}}</td><td>{{.Issuer}}</td><td>{{.NotAfter.Format "2006-01-02"}}</td><td>{{.SHA256}}</td></tr>
{{end}}</tbody>
</table>
</div>
{{else}}<p class="empty">None.</p>{{end}}
</section>
<form method="post" action="/services/{{.Name}}/certificates">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<input type="hidden" name="cfgver" value="{{.CfgVer}}">
<div class="field">
<label for="pem">Paste PEM certificates (replaces the current ones)</label>
<textarea id="pem" name="pem" rows="10" autocomplete="off" spellcheck="false"></textarea>
</div>
<div class="actions"><button type="submit">Set certificates</button>{{if .Certs}} <button type="submit" name="remove" value="1" formnovalidate>Remove certificates</button>{{end}}</div>
</form>
<p><a href="/#services">Back to the services</a></p>
{{template "layout-bottom"}}
{{end}}
`
