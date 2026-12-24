package tui

import (
	"maps"
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The kit form marks a changed row and names its last saved value by comparing with the values it was opened with.
// The editor builds the kit form anew whenever its rows change, so each one opens on the saved rows and then takes
// the current ones.

// keepPristine takes the rows of the open form as saved, or as what it opened with.
func (m *Model) keepPristine() {
	m.pristine, m.pristineRows = m.formState(), slices.Clone(m.fields)
	for i := range m.pristineRows {
		f := &m.pristineRows[i]
		f.selected, f.labels, f.excluded = maps.Clone(f.selected), maps.Clone(f.labels), maps.Clone(f.excluded)
		f.entries = slices.Clone(f.entries)
		if f.kind == fieldMasked {
			f.text = ""
		}
	}
}

// renamePristine gives the saved row label the name an entry was renamed to while its form stays open.
func (m *Model) renamePristine(label, name string) {
	m.pristine = rowsOf(m.pristine, label, &name)
	for i := range m.pristineRows {
		if m.pristineRows[i].label == label {
			m.pristineRows[i].text = name
		}
	}
}

// newKitForm builds the kit form of the rows, nil where the kit does not take them.
func (m *Model) newKitForm() *kittui.Form {
	spec, ok := m.kitFormSpec()
	if !ok {
		return nil
	}
	if !spec.Creates {
		if saved, ok := m.savedSpec(spec); ok {
			form, err := kittui.NewForm(saved, keymap, formTexts{m})
			if err == nil && form.Rebuild(spec) == nil {
				return form
			}
		}
	}
	form, err := kittui.NewForm(spec, keymap, formTexts{m})
	if err != nil {
		return nil
	}
	return form
}

// savedSpec is the form with the rows as they were saved last. A list shows a summary, which may read the same for
// other entries, so the saved one names its entries then.
func (m *Model) savedSpec(current kittui.FormSpec) (kittui.FormSpec, bool) {
	rows := m.fields
	defer func() { m.fields = rows }()
	m.fields = m.pristineRows
	saved, ok := m.kitFormSpec()
	for i := range saved.Fields {
		s := &saved.Fields[i]
		at := slices.IndexFunc(current.Fields, func(f kittui.FormField) bool { return f.ID == s.ID })
		now := slices.IndexFunc(rows, func(f field) bool { return f.label == string(s.ID) })
		was := slices.IndexFunc(m.fields, func(f field) bool { return f.label == string(s.ID) })
		if s.Kind != kittui.FieldList || at < 0 || now < 0 || was < 0 || current.Fields[at].Value.Text != s.Value.Text ||
			rows[now].stateValue() == m.fields[was].stateValue() {
			continue
		}
		if names := m.logText(strings.Join(m.fields[was].listed(), ", ")); names != "" {
			s.Value.Text = names
		}
	}
	return saved, ok
}

// listed are the entries of a list row.
func (f field) listed() []string {
	switch f.kind {
	case fieldToolList:
		return f.marked()
	case fieldTargets, fieldPaths:
		return f.entries
	}
	return nil
}
