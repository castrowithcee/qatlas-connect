package web

import "strings"

// overviewTemplate renders the secretfree overview, together with the admin status and its masked
// passphrase form, inside the shared layout (see layoutTemplates), with no external asset, no inline style,
// and no inline script, so the content security policy this server sends is never a compromise; the form's own
// submission is the one thing form-action 'self' loosens.
var overviewTemplate = strings.TrimSpace(`
{{template "layout-top" (page "Overview" "overview")}}
<h1>Overview</h1>
{{if .Notice}}<p class="notice notice-ok" role="status">{{.Notice}}</p>{{end}}

{{if .VaultMissing}}
<section class="section" id="next" aria-labelledby="next-heading">
<h2 id="next-heading">Next step</h2>
<p class="actions"><a href="{{path "/vault/new"}}">Set up the vault</a></p>
</section>
{{end}}

<section class="section" id="admin" aria-labelledby="admin-heading">
<h2 id="admin-heading">Admin</h2>
{{if .VaultNoPassphrase}}
<p class="notice notice-error" role="alert">No passphrase: the vault is left from an earlier version without one, so it neither hands out nor stores a secret. Set one in a terminal with <code>qconnect vault encrypt</code> or in <code>qconnect tui</code>. Every secret in it is kept.</p>
{{end}}
{{if .AdminUnprotected}}
<p class="notice notice-ok" role="status">{{if .VaultMissing}}There is no vault yet, so no passphrase protects changes: every coupled browser may manage.{{else}}This vault holds no passphrase: every coupled browser may manage without one.{{end}}</p>
{{else if .AdminActive}}
<p class="notice notice-ok" role="status">Admin approval active{{if .AdminRemainingText}} ({{.AdminRemainingText}}){{end}}.</p>
{{else}}
<p class="notice" role="status">Admin approval not active. Enter the vault passphrase to change credentials or connections.</p>
<form method="post" action="{{path "/admin"}}">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="field">
<label for="admin-passphrase">Vault passphrase</label>
<input id="admin-passphrase" type="password" name="passphrase" autocomplete="off"{{if .AdminError}} aria-invalid="true" aria-describedby="admin-passphrase-error"{{end}}>
{{if .AdminError}}<p class="field-error" id="admin-passphrase-error">{{.AdminError}}{{if .HasRecoveryKey}}. If you forgot it, set a new one with your recovery key in a terminal, in <code>qconnect tui</code> or with <code>qconnect vault passphrase --recovery-key</code>.{{end}}</p>{{end}}
</div>
<button type="submit">Approve</button>
</form>
{{if .Interrupted}}
<p class="notice notice-error" role="alert">Starting over with an empty vault was cut off, so no passphrase opens the vault now. Nothing is lost. <a href="{{path "/vault/start-over"}}">Finish starting over</a></p>
{{else if .CanStartOver}}
<p class="actions"><a href="{{path "/vault/start-over"}}">Passphrase and recovery key lost?</a></p>
{{end}}
{{end}}
{{if .VaultKept}}
<p class="notice notice-ok" role="status">The vault is kept unlocked: it opens by itself after a restart, and idle time and maximum unlock do not apply. Locking it removes the machine key.</p>
{{end}}
</section>

{{if .LoadError}}
<p class="notice notice-error" role="alert">The configuration could not be loaded, so its entries are not shown: {{.LoadError}}</p>
{{else}}
{{if .Findings}}
<section class="section" id="renames" aria-labelledby="renames-heading">
<h2 id="renames-heading">Renames found in the vault</h2>
{{template "findings" .Findings}}
</section>
{{end}}

<section class="section" id="providers" aria-labelledby="providers-heading">
<h2 id="providers-heading">Providers</h2>
<div class="table-wrap" role="region" aria-labelledby="providers-heading" tabindex="0">
<table>
<thead><tr><th scope="col">Provider</th><th scope="col">Description</th><th scope="col">Note</th><th scope="col">Tools</th><th scope="col">Connections</th><th scope="col">Configured</th></tr></thead>
<tbody>
{{range .Providers}}<tr><td>{{.Provider}}</td><td>{{.Description}}</td><td>{{.Note}}</td><td>{{.Tools}}</td><td>{{.Connections}}</td><td>{{.Configured}}</td></tr>
{{end}}</tbody>
</table>
{{if not .Providers}}<p class="empty">No providers.</p>{{end}}
</div>
</section>

<section class="section" id="services" aria-labelledby="services-heading">
<h2 id="services-heading">Services</h2>
<div class="table-wrap" role="region" aria-labelledby="services-heading" tabindex="0">
<table>
<thead><tr><th scope="col">Name</th><th scope="col">Provider</th><th scope="col">Address</th><th scope="col">Certificates</th></tr></thead>
<tbody>
{{range .Services}}<tr><td>{{.Name}}</td><td>{{.Provider}}</td><td>{{.BaseURL}}</td><td><a href="{{path "/services/" .Name "/certificates"}}">Manage</a></td></tr>
{{end}}</tbody>
</table>
{{if not .Services}}<p class="empty">No services.</p>{{end}}
</div>
</section>

<section class="section" id="credentials" aria-labelledby="credentials-heading">
<h2 id="credentials-heading">Credentials</h2>
{{if .CredentialsUsable}}<p class="actions"><a href="{{path "/credentials/new"}}">Add a credential</a> <a href="{{path "/credentials/new/payload"}}">Add a payload credential</a></p>{{end}}
<div class="table-wrap" role="region" aria-labelledby="credentials-heading" tabindex="0">
<table>
<thead><tr><th scope="col">Name</th><th scope="col">Provider</th><th scope="col">Type</th></tr></thead>
<tbody>
{{range .Credentials}}<tr><td>{{if $.CredentialsUsable}}<a href="{{path "/credentials/" .Name}}">{{.Name}}</a>{{else}}{{.Name}}{{end}}</td><td>{{.Provider}}</td><td>{{.Type}}</td></tr>
{{end}}</tbody>
</table>
{{if not .Credentials}}<p class="empty">No credentials yet.</p>{{end}}
</div>
</section>

<section class="section" id="connections" aria-labelledby="connections-heading">
<h2 id="connections-heading">Connections</h2>
{{if .CredentialsUsable}}<p class="actions"><a href="{{path "/connections/new"}}">Set up a connection</a></p>{{end}}
<div class="table-wrap" role="region" aria-labelledby="connections-heading" tabindex="0">
<table>
<thead><tr><th scope="col">Name</th><th scope="col">Provider</th><th scope="col">Description</th><th scope="col">Effects</th><th scope="col">Tools</th><th scope="col">State</th></tr></thead>
<tbody>
{{range .Connections}}<tr><td>{{if $.CredentialsUsable}}<a href="{{path "/connections/" .Name}}">{{.Name}}</a>{{else}}{{.Name}}{{end}}</td><td>{{.Provider}}</td><td>{{.Description}}</td><td>{{.Effects}}</td><td>{{.Tools}}</td><td>{{.State}}{{if .ActiveUntil}} (until {{.ActiveUntil}}){{end}}</td></tr>
{{end}}</tbody>
</table>
{{if not .Connections}}<p class="empty">No connections yet.</p>{{end}}
</div>
</section>
{{end}}
{{template "layout-bottom"}}
`)
