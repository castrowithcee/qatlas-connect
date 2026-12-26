package web

const startOverTemplates = `
{{define "start-over"}}
{{template "layout-top" (page "Start over with an empty vault" "overview")}}
<h1>{{if .Interrupted}}Finish starting over{{else}}Start over with an empty vault{{end}}</h1>
{{if .Notice}}<p class="notice" role="status">{{.Notice}}</p>{{end}}
{{if .Error}}<p class="notice notice-error" role="alert">{{.Error}}</p>{{end}}
{{if .Interrupted}}
<p class="notice" role="status">Starting over was cut off, so no passphrase opens the vault now. The old vault is not lost. Finish it, and you have an empty vault.</p>
{{else}}
<p>This is for a passphrase and a recovery key that are both lost.</p>
{{end}}
{{if .HasRecoveryKey}}
<p class="notice" role="status">Do you have the recovery key? Then use it instead, in a terminal, in <code>qconnect tui</code> or with <code>qconnect vault passphrase --recovery-key</code>. It sets a new passphrase, and you lose nothing.</p>
{{end}}
<p><strong>You lose</strong> every password and key in the vault, the approvals of your connections, the agent tokens and the vault settings.</p>
<p><strong>You keep</strong> your services and connections, and the old vault, still encrypted, in a folder of its own.</p>
<p class="actions"><a href="{{path "/"}}">Cancel, change nothing</a></p>
<form method="post" action="{{path "` + startOverPath + `"}}">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="choice"><input id="agree" type="checkbox" name="agree" value="1" autocomplete="off" required> <label for="agree">I want to start over with an empty vault</label></div>
<button type="submit">Choose a new passphrase</button>
</form>
{{template "layout-bottom"}}
{{end}}

{{define "start-over-passphrase"}}
{{template "layout-top" (page "Start over with an empty vault" "overview")}}
<h1>Passphrase for the new vault</h1>
{{if .Error}}<p class="notice notice-error" role="alert">{{.Error}}</p>{{end}}
<p>Choose a new passphrase. The button then sets the old vault aside and makes the empty one.</p>
<form method="post" action="{{path "` + startOverPassphrasePath + `"}}">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<input type="hidden" name="agreed" value="{{.Agreed}}">
<div class="field">
<label for="passphrase">New passphrase</label>
<input id="passphrase" type="password" name="passphrase" autocomplete="new-password">
</div>
<div class="field">
<label for="passphrase-confirm">Confirm</label>
<input id="passphrase-confirm" type="password" name="passphrase_confirm" autocomplete="new-password">
</div>
<button type="submit">Start over</button>
</form>
<p class="actions"><a href="{{path "/"}}">Cancel, change nothing</a></p>
{{template "layout-bottom"}}
{{end}}

{{define "started-over"}}
{{template "layout-top" (page "The vault is empty now" "overview")}}
<h1>The vault is empty now</h1>
{{if .Error}}<p class="notice notice-error" role="alert">{{.Error}}</p>{{end}}
<p>The new passphrase applies from now on.</p>
{{if .Folders}}
<p>The old vault is kept, still encrypted. Its old passphrase opens it, should you find it again:</p>
<ul>{{range .Folders}}<li><code>{{.}}</code></li>{{end}}</ul>
{{end}}
{{if .Credentials}}
<p>These credentials need their secret again:</p>
<ul>{{range .Credentials}}<li>{{.}}</li>{{end}}</ul>
<p>Enter each secret again on the page of its credential, or import an encrypted export in a terminal, in <code>qconnect tui</code> or with <code>qconnect config import</code>. A connection works again once it has its secret and you approved it, in <code>qconnect tui</code> or with <code>qconnect vault approve</code>.</p>
{{end}}
{{if .Consent}}<p class="notice" role="status">The consent of {{.Consent}} that was under way ended with the old vault. Start it again from the page of the credential.</p>{{end}}
{{range .Warnings}}<p class="notice notice-error" role="alert">{{.}}</p>{{end}}
<form method="post" action="{{path "` + startOverGoOnPath + `"}}">
<input type="hidden" name="csrf" value="{{.CSRF}}">
{{if .PlainCopies}}
<p class="notice notice-error" role="alert">Anyone can read these copies of an earlier vault, and they may hold lost secrets. Every entry of the new passphrase deletes them, also in another window or a terminal, and so does the next step. Take out what you need before:</p>
<ul>{{range .PlainCopies}}<li><code>{{.}}</code></li>{{end}}</ul>
<div class="choice"><input id="taken" type="checkbox" name="taken" value="1" autocomplete="off" required> <label for="taken">I have what I need, delete these copies</label></div>
{{end}}
<p>Next you see the recovery key of the new vault, once.</p>
<button type="submit">Continue</button>
</form>
{{template "layout-bottom"}}
{{end}}
`
