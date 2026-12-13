package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// payloadModel is the table fixture with the payload secret billing, whose fields username and password are
// stored, and its form open on the password row.
func payloadModel(t *testing.T) *Model {
	t.Helper()
	m := sizedModel(groupModel(t), 140, 40)
	m.cfg.Credentials["billing"] = config.Credential{Type: config.CredentialTypeKeyring, Forward: true,
		Fields: []string{"username", "password"}}
	openSectionByName(t, m, sectionCredentials)
	m.openForm("billing")
	focusField(t, m, "password")
	return m
}

// kitCredentialScreens are the credential and payload forms on the kit's Form for the key line and click
// tests: a new credential, a saved keyring credential on a role, an env credential on its variable, and a
// saved payload secret on a value row.
func kitCredentialScreens() []struct {
	name  string
	build func(t *testing.T) *Model
} {
	saved := func(name, role string) func(t *testing.T) *Model {
		return func(t *testing.T) *Model {
			m := sizedModel(groupModel(t), 140, 40)
			openSectionByName(t, m, sectionCredentials)
			m.openForm(name)
			focusField(t, m, role)
			return m
		}
	}
	return []struct {
		name  string
		build func(t *testing.T) *Model
	}{
		{"new credential form", func(t *testing.T) *Model {
			m := sizedModel(groupModel(t), 140, 40)
			openSectionByName(t, m, sectionCredentials)
			m.openForm("")
			return m
		}},
		{"keyring credential on a role", saved("wiki-reader", "token-id")},
		{"env credential on its variable", saved("tracker-bot", "token")},
		{"payload form on a value row", payloadModel},
	}
}

// The credential form, new, saved and copied, and the payload form run on the kit's Form: a role row is a
// variable name to type under env and a list row under keyring or vault, and a payload value is masked and
// stored where the secret already has one.
func TestCredentialAndPayloadFormsRunOnTheKitForm(t *testing.T) {
	for name, c := range map[string]struct {
		open func(m *Model)
		want map[string]kittui.FieldKind
	}{
		"new":   {func(m *Model) { m.openForm("") }, map[string]kittui.FieldKind{"name": kittui.FieldText, providerLabel: kittui.FieldList, storageLabel: kittui.FieldChoice}},
		"saved": {func(m *Model) { m.openForm("wiki-reader") }, map[string]kittui.FieldKind{"token-id": kittui.FieldList, "token-secret": kittui.FieldList}},
		"copy":  {func(m *Model) { m.openEntry("", "wiki-reader") }, map[string]kittui.FieldKind{"token-id": kittui.FieldList}},
		"env":   {func(m *Model) { m.openForm("tracker-bot") }, map[string]kittui.FieldKind{"token": kittui.FieldText}},
		"payload": {func(m *Model) {
			m.cfg.Credentials["billing"] = config.Credential{Type: config.CredentialTypeKeyring, Forward: true, Fields: []string{"username"}}
			m.openForm("billing")
		}, map[string]kittui.FieldKind{storageLabel: kittui.FieldReadOnly, "description": kittui.FieldText,
			"username": kittui.FieldMasked, payloadNewLabel: kittui.FieldText}},
		"new payload": {func(m *Model) { m.openPayloadNew() }, map[string]kittui.FieldKind{storageLabel: kittui.FieldChoice, payloadNewLabel: kittui.FieldText}},
	} {
		m := sizedModel(groupModel(t), 140, 40)
		openSectionByName(t, m, sectionCredentials)
		c.open(m)
		m.render()
		kinds := kitKinds(t, m)
		for label, kind := range c.want {
			if kinds[label] != kind {
				t.Errorf("%s: row %q is %q on the kit form, want %q", name, label, kinds[label], kind)
			}
		}
	}
	m := payloadModel(t)
	spec, _ := m.kitFormSpec()
	for _, f := range spec.Fields {
		if f.Kind == kittui.FieldMasked && (!f.Stored || f.Value.Text != "") {
			t.Errorf("the value row %q: stored %t, value %q; want stored without a value", f.ID, f.Stored, f.Value.Text)
		}
	}
	if got := m.kf.form.Values()[kittui.FieldID(storageLabel)].Text; got != valueText(storageLabel, storageKeyring) {
		t.Errorf("the read-only storage row reads %q", got)
	}
}

// A change of the storage builds the role rows anew in the kind of the place, and a variable name typed under
// env is still there after a way through keyring and back. A change of the provider keeps a name typed into
// a role both providers know.
func TestKitCredentialRolesFollowStorageAndProvider(t *testing.T) {
	m := sizedModel(groupModel(t), 140, 40)
	openSectionByName(t, m, sectionCredentials)
	m.openForm("loose")
	focusField(t, m, "token")
	typeText(t, m, "_NEXT")
	focusField(t, m, storageLabel)
	selectChoice(t, m, storageKeyring)
	m.render()
	if kind := kitKinds(t, m)["token"]; kind != kittui.FieldList {
		t.Fatalf("under keyring the role is %q, want a list row", kind)
	}
	selectChoice(t, m, storageEnv)
	m.render()
	if kind := kitKinds(t, m)["token"]; kind != kittui.FieldText || m.fieldValue("token") != "X_NEXT" {
		t.Fatalf("back under env the role is %q with %q, want the typed name X_NEXT", kind, m.fieldValue("token"))
	}
	focusField(t, m, providerLabel)
	deliver(m, m.choose("tracker"))
	m.render()
	if got := m.kf.form.Values()[kittui.FieldID("token")].Text; got != "X_NEXT" || m.fieldValue("token") != "X_NEXT" {
		t.Errorf("after the provider changed the role reads %q, want X_NEXT kept", got)
	}
}

// The hint of a variable row says where the variable resolves from, which the old row drew beside its value.
func TestKitCredentialEnvRowSaysWhereItResolves(t *testing.T) {
	m := sizedModel(groupModel(t), 140, 40)
	openSectionByName(t, m, sectionCredentials)
	m.openForm("tracker-bot")
	focusField(t, m, "token")
	if hint := m.kitHint("token"); !strings.HasPrefix(hint, tr(tFormKitEnvSource, m.envSource(m.fieldValue("token")))) {
		t.Errorf("the hint of the variable row is %q", hint)
	}
}

// Enter and a click on a role row of a saved credential open the masked prompt, the delete key asks before
// it removes the stored secret, and on a new credential both say to save it first.
func TestKitCredentialRoleRowOpensThePromptAndDeletes(t *testing.T) {
	for _, click := range []bool{false, true} {
		m := kitCredentialScreens()[1].build(t)
		if click {
			clickTarget(t, m, formTarget(t, m, formFieldItem+"token-id"))
		} else {
			press(t, m, firstKey(t, actEnter))
		}
		if m.screen != screenSecret || m.secretRole != "token-id" {
			t.Errorf("click %t: screen %v for %q, want the masked prompt of token-id", click, m.screen, m.secretRole)
		}
	}
	m := kitCredentialScreens()[1].build(t)
	press(t, m, firstKey(t, actDelete))
	if m.screen != screenConfirm || m.confirmRole != "token-id" {
		t.Errorf("delete on the role: screen %v for %q, want the question before removing", m.screen, m.confirmRole)
	}
	m = kitCredentialScreens()[0].build(t)
	focusField(t, m, "token-id")
	clickTarget(t, m, formTarget(t, m, formFieldItem+"token-id"))
	if m.screen != screenForm || m.fail != tr(tSecretSaveTheCredentialFirstThen) {
		t.Errorf("a role of a new credential: screen %v, fail %q", m.screen, m.fail)
	}
}

// A value typed into a payload row stays in the kit form when a field is added, which builds it anew, and
// appears in no drawing, message, comparison of the form, selection or file; only the store gets it.
func TestKitPayloadFormKeepsTypedValuesOutOfEveryView(t *testing.T) {
	const canary = "canary-kitform-masked-5e2a"
	h := newPayloadHarness(t, false)
	sizedModel(h.m, 140, 40)
	h.startPayload(t, "billing", storageKeyring, "")
	h.addField(t, "username", canary)
	h.typeText(t, "password")
	h.press(t, "enter")
	m := h.m
	m.render()
	if got := m.kf.form.Values()[kittui.FieldID("username")].Text; got != canary || m.fieldValue("username") != canary {
		t.Fatal("the value typed before the form was built anew is lost")
	}
	if label := m.fields[m.focus].label; label != "password" {
		t.Fatalf("the focus is on %q after adding a field, want its value row", label)
	}
	if !strings.Contains(ansi.Strip(m.render()), "entered") {
		t.Errorf("the value row does not say that a value was entered:\n%s", ansi.Strip(m.render()))
	}
	press(t, m, firstKey(t, actSave))
	h.see()
	copied := dragValue(t, m, "username")
	for name, place := range map[string]string{"kit form state": m.kitFormState(), "seen": m.kf.seen,
		"form state": m.formState(), "pristine": m.pristine, "view": m.View().Content, "selection": copied,
		"problems": fmt.Sprint(m.kitProblems()) + m.otherProblems()} {
		if strings.Contains(place, canary) {
			t.Errorf("the typed value is in the %s", name)
		}
	}
	h.neverShown(t, canary)
}

// dragValue drags over the whole value the kit form shows in the row label and returns what it copied.
func dragValue(t *testing.T, m *Model, label string) string {
	t.Helper()
	row := formTarget(t, m, formFieldItem+label)
	for _, v := range m.listTargets {
		r := v.Rect
		if v.Zone == kittui.ZoneForm && v.Item == "" && r.Y >= row.Rect.Y && r.Y < row.Rect.Y+row.Rect.Height && r.Width < row.Rect.Width {
			copied, ok := drag(t, m, r.X, r.Y, r.X+r.Width-1, r.Y+r.Height-1)
			if !ok || copied == "" {
				t.Fatalf("a drag over the value of %q copied %q (%t)", label, copied, ok)
			}
			return copied
		}
	}
	t.Fatalf("the value of %q is not selectable", label)
	return ""
}
