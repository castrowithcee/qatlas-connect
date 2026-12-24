package web

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The actions of a form of the temporary tools section, as its submit buttons name them.
const (
	temporaryOffer = "offer"
	temporaryEnd   = "end"
)

// temporaryRow is one running temporary entry of a connection. Text is the entry as a person reads it, so a
// prefix shows that it is what offers its tools.
type temporaryRow struct{ Tool, Text, Until string }

// temporaryView is the section of a connection page that offers single tools for a limited time. Custom is the
// typed duration of a refused form.
type temporaryView struct {
	Show    bool
	Off     bool
	Rows    []temporaryRow
	Choices []optionRow
	Steps   []optionRow
	Custom  string
}

// temporaryViewOf reads the section of the connection name at now. form holds the values of a refused form, nil
// for a fresh page.
func temporaryViewOf(cfg *config.Config, name string, now time.Time, form url.Values) temporaryView {
	conn := cfg.Connections[name]
	metadata, _ := cfg.ProviderMetadata(cfg.Services[conn.Service].Provider)
	view := temporaryView{Show: len(metadata.Tools) > 0, Off: conn.Off(now),
		Steps: selectOptions(manage.LimitSteps(), form.Get("for")), Custom: form.Get("custom")}
	for _, entry := range conn.WithoutExpiredTools(now).TemporaryTools {
		view.Rows = append(view.Rows, temporaryRow{Tool: entry.Tool, Text: toolEntryText(metadata, entry.Tool),
			Until: manage.LimitText(entry.UntilCanonical())})
	}
	for _, tool := range manage.TemporaryChoices(cfg, name, now) {
		view.Choices = append(view.Choices, optionRow{Value: tool.ID, Label: tool.ID + " (" + string(tool.Effect) + ")",
			Selected: tool.ID == form.Get("tool")})
	}
	return view
}

// withTemporaryTools adds to tools, how a page reads the lasting selection of conn, the temporary tools that run
// at now with their ends.
func withTemporaryTools(tools string, cfg *config.Config, conn config.Connection, now time.Time) string {
	metadata, _ := cfg.ProviderMetadata(cfg.Services[conn.Service].Provider)
	var parts []string
	for _, entry := range conn.WithoutExpiredTools(now).TemporaryTools {
		parts = append(parts, toolEntryText(metadata, entry.Tool)+" until "+manage.LimitText(entry.UntilCanonical()))
	}
	switch {
	case len(parts) == 0:
		return tools
	case conn.Tools != nil && len(conn.Tools) == 0:
		return "only for a limited time: " + strings.Join(parts, ", ")
	}
	return tools + "; for a limited time: " + strings.Join(parts, ", ")
}

// handleSetTemporary offers, extends, or ends one temporary tool of an existing connection. The core sets the end
// by its own clock and approves the connection only for this change.
func (s *Server) handleSetTemporary(w http.ResponseWriter, r *http.Request, grant adminGrant) {
	if !s.credentialsReady(w) {
		return
	}
	name := r.PathValue("name")
	cfg, rev, err := s.svc.Load()
	if err != nil {
		http.Error(w, s.redact(err.Error()), http.StatusInternalServerError)
		return
	}
	conn, ok := cfg.Connections[name]
	if !ok {
		http.Error(w, "unknown connection", http.StatusNotFound)
		return
	}
	fail := func(errText string) {
		data := s.connectionResult(cfg, name, conn, "", "")
		data.Error, data.Temporary = errText, temporaryViewOf(cfg, name, s.now(), r.PostForm)
		s.renderConnectionPage(w, data)
	}
	if string(rev) != r.PostFormValue("cfgver") {
		fail(errConfigChanged)
		return
	}
	edit := manage.TemporaryEdit{Tool: r.PostFormValue("tool")}
	switch r.PostFormValue("action") {
	case temporaryEnd:
	case temporaryOffer:
		duration := strings.TrimSpace(r.PostFormValue("custom"))
		if duration == "" {
			duration = r.PostFormValue("for")
		}
		if edit.Span, err = manage.ParseLimit(duration); err != nil {
			fail(err.Error())
			return
		}
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	saved, err := s.svc.SaveTemporaryTools(grant.proof, cfg, rev, name, edit)
	if err != nil {
		fail(s.saveFailure(err))
		return
	}
	notice := temporaryNotice(saved.Config.Connections[name], edit)
	if approved := s.approvalText(saved.Approval); approved != "" {
		notice += "; " + approved
	}
	s.redirectWithNotice(w, r, "/connections/"+url.PathEscape(name), withWarning(notice, saved.Warning))
}

// temporaryNotice says what a saved edit left for its tool.
func temporaryNotice(conn config.Connection, edit manage.TemporaryEdit) string {
	i := slices.IndexFunc(conn.TemporaryTools, func(entry config.TemporaryTool) bool { return entry.Tool == edit.Tool })
	if i < 0 {
		return "Ended: " + edit.Tool
	}
	return "Saved: " + edit.Tool + " until " + manage.LimitText(conn.TemporaryTools[i].UntilCanonical())
}

// temporaryTemplates defines the section of the connection page; it is rendered with connectionResultData.
const temporaryTemplates = `
{{define "temporary-duration"}}
<div class="field">
<label for="for-{{.ID}}">Offer for</label>
<select id="for-{{.ID}}" name="for">
{{range .Steps}}<option value="{{.Value}}"{{if .Selected}} selected{{end}}>{{.Label}}</option>
{{end}}</select>
</div>
<div class="field">
<label for="custom-{{.ID}}">Or another duration</label>
<input id="custom-{{.ID}}" type="text" name="custom" value="{{.Custom}}" autocomplete="off" placeholder="45m, 2h30m or 3d">
</div>
{{end}}

{{define "temporary-tools"}}
{{if .Temporary.Show}}
<section class="section" id="temporary" aria-labelledby="temporary-heading">
<h2 id="temporary-heading">Tools for a limited time</h2>
<p>Offer a tool until a time you choose. After that it is refused again by itself, and every other tool stays as it is.</p>
{{if .Temporary.Off}}<p class="notice" role="status">This connection is switched off, so it offers none of them until it is on again.</p>{{end}}
{{if .Temporary.Rows}}
<div class="table-wrap" role="region" aria-labelledby="temporary-heading" tabindex="0">
<table>
<thead><tr><th scope="col">Tool</th><th scope="col">Offered until</th><th scope="col">Change</th></tr></thead>
<tbody>
{{range $i, $row := .Temporary.Rows}}<tr>
<td>{{$row.Text}}</td>
<td>{{$row.Until}}</td>
<td><form method="post" action="{{path "/connections/" $.Name "/temporary"}}" aria-label="Change {{$row.Tool}}">
<input type="hidden" name="csrf" value="{{$.CSRF}}">
<input type="hidden" name="cfgver" value="{{$.CfgVer}}">
<input type="hidden" name="tool" value="{{$row.Tool}}">
<div class="field-row">{{template "temporary-duration" (duration $i $.Temporary.Steps "")}}</div>
<div class="actions"><button type="submit" name="action" value="offer">Set new end</button> <button type="submit" name="action" value="end">End now</button></div>
</form></td>
</tr>
{{end}}</tbody>
</table>
</div>
{{end}}
{{if .Temporary.Choices}}
<form method="post" action="{{path "/connections/" .Name "/temporary"}}">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<input type="hidden" name="cfgver" value="{{.CfgVer}}">
<fieldset class="field">
<legend>Offer a tool</legend>
<div class="field">
<label for="temporary-tool">Tool</label>
<select id="temporary-tool" name="tool">
{{range .Temporary.Choices}}<option value="{{.Value}}"{{if .Selected}} selected{{end}}>{{.Label}}</option>
{{end}}</select>
</div>
<div class="field-row">{{template "temporary-duration" (duration "new" .Temporary.Steps .Temporary.Custom)}}</div>
</fieldset>
<div class="actions"><button type="submit" name="action" value="offer">Offer for this time</button></div>
</form>
{{else}}<p class="empty">There is no further tool to offer for a limited time.</p>
{{end}}
</section>
{{end}}
{{end}}
`

// durationFields is what the "temporary-duration" template renders; ID keeps the field ids of a page apart.
type durationFields struct {
	ID     any
	Steps  []optionRow
	Custom string
}

func newDurationFields(id any, steps []optionRow, custom string) durationFields {
	return durationFields{ID: id, Steps: steps, Custom: custom}
}
