package web

import (
	"context"
	"sync"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// Where secrets are kept is chosen under Advanced, closed until a person opens it. A system keyring that
// cannot be used here stays listed and is marked, but cannot be newly chosen.

const (
	advancedKeyringOff = "the system keyring cannot be used here, so it cannot be chosen; choose another " +
		"place under Advanced"
	keyringSwappedNote = "The system keyring cannot be used here, so the vault is chosen."
)

// keyringProbe reports whether the system keyring cannot be used here. One request asks at most once, since
// the question may take as long as the readiness limit.
type keyringProbe func() bool

func (s *Server) probeKeyring() keyringProbe {
	return sync.OnceValue(func() bool { return s.secrets.StoreReady(context.Background()) != nil })
}

type storageChoice struct {
	Value, Label      string
	Checked, Disabled bool
}

// storageSection is the Advanced section of a form that creates a credential.
type storageSection struct {
	Field, Legend, Hint, Note, Selected string
	Choices                             []storageChoice
}

// credentialPlaces are the places of an ordinary credential, payloadPlaces those of a payload credential.
var (
	credentialPlaces = []string{config.CredentialTypeVault, config.CredentialTypeKeyring, config.CredentialTypeEnv}
	payloadPlaces    = credentialPlaces[:2]
)

func placeText(place string) string {
	switch place {
	case config.CredentialTypeVault:
		return "the vault"
	case config.CredentialTypeKeyring:
		return "the system keyring"
	case config.CredentialTypeEnv:
		return "environment variables"
	}
	return place
}

// newStorageSection builds the choice for the form field named field, starting on chosen. An unusable
// keyring is never what a new credential starts on.
func newStorageSection(field, legend, chosen, hint string, places []string, unusable keyringProbe) storageSection {
	off := unusable()
	section := storageSection{Field: field, Legend: legend, Hint: hint, Selected: chosen}
	if off && chosen == config.CredentialTypeKeyring {
		section.Selected, section.Note = config.CredentialTypeVault, keyringSwappedNote
	}
	for _, place := range places {
		choice := storageChoice{Value: place, Label: placeText(place), Checked: place == section.Selected}
		if off && place == config.CredentialTypeKeyring {
			choice.Label, choice.Disabled = choice.Label+" (not available)", true
		}
		section.Choices = append(section.Choices, choice)
	}
	return section
}

// keptIn says where an existing credential keeps its secrets.
func keptIn(place string, unusable keyringProbe) string {
	text := placeText(place)
	if place == config.CredentialTypeKeyring && unusable() {
		text += " (not available)"
	}
	return text
}

// refusedKeyring is why a new credential cannot use place, "" when it can.
func refusedKeyring(place string, unusable keyringProbe) string {
	if place == config.CredentialTypeKeyring && unusable() {
		return advancedKeyringOff
	}
	return ""
}

// refusedCandidate is refusedKeyring for the new credential a guided setup would save.
func refusedCandidate(cand manage.ConnectionCandidate, unusable keyringProbe) string {
	if !cand.NewCredential {
		return ""
	}
	return refusedKeyring(cand.Config.Credentials[cand.Config.Connections[cand.Name].Credential].Type, unusable)
}

// storageTemplates defines the Advanced section, for a new credential and for an existing one.
const storageTemplates = `
{{define "storage"}}
{{if .Note}}<p class="notice" role="status">{{.Note}}</p>{{end}}
<details class="advanced field">
<summary>Advanced</summary>
<fieldset class="field">
<legend>{{.Legend}}</legend>
{{$field := .Field}}{{range .Choices}}<div class="choice"><input id="{{$field}}-{{.Value}}" type="radio" name="{{$field}}" value="{{.Value}}"{{if .Checked}} checked{{end}}{{if .Disabled}} disabled{{end}}> <label for="{{$field}}-{{.Value}}">{{.Label}}</label></div>
{{end}}<p class="hint">{{.Hint}}</p>
</fieldset>
</details>
{{end}}

{{define "stored"}}
<details class="advanced field">
<summary>Advanced</summary>
<p>Secrets are kept in: {{.}}</p>
</details>
{{end}}
`
