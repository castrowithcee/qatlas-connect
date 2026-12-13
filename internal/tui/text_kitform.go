package tui

import "strings"

// Texts of the rows that work differently on the kit form, kept apart from the large catalogs.
const (
	tFormSpaceTicksTheEffects      textID = "FormSpaceTicksTheEffects"
	tFormSpaceTicksProviderEffects textID = "FormSpaceTicksProviderEffects"
	tFormCreateButton              textID = "FormCreateButton"
	tFormKitIDHint                 textID = "FormKitIDHint"
	tFormKitEnvSource              textID = "FormKitEnvSource"
	tSetupNextButton               textID = "SetupNextButton"
)

func init() {
	for id, texts := range map[textID]string{
		tFormSpaceTicksTheEffects:      "{space} ticks the effect at the cursor|{space} hakt den Effect am Cursor an",
		tFormSpaceTicksProviderEffects: "{space} ticks this provider's effects; every tool of the ticked effects is offered; default currently means %s; selecting none denies every operation|{space} hakt die Effects dieses Providers an; jedes Tool der angehakten Effects wird angeboten; Standard heißt derzeit %s; ohne Haken ist jede Operation verboten",
		tFormCreateButton:              "create|anlegen",
		// The id row takes no focus on the kit form, so nothing copies it there.
		tFormKitIDHint: "read-only|schreibgeschützt",
		// Where the variable named in an env row resolves from: env or missing.
		tFormKitEnvSource: "resolves from: %s|aufgelöst aus: %s",
		tSetupNextButton:  "next|weiter",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}
