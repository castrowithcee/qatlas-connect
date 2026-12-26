// Package uiprefs holds what is Connect's own in the device-local preferences file tui.yaml: the names of its
// themes and start view, and the earlier forms of the file that still load. The kit's uiprefs package reads,
// checks and writes the file.
package uiprefs

import (
	"maps"
	"os"
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	kitprefs "github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The names of Connect's own themes.
const (
	ThemeQatlasDark  = "qatlas dark"
	ThemeQatlasLight = "qatlas light"
)

// The values a form offers for the mouse row.
const (
	ChoiceMouseOn  = "on"
	ChoiceMouseOff = "off"
)

// DefaultStart is the area the editor opens on by default.
const DefaultStart = "overview"

// formatVersion is written to every file a save writes. A file without it was written before unicode became
// the default icons value, when a save wrote the old default none explicitly; that none is not a choice.
// Earlier versions read the marker too, so they keep a none that was chosen.
const formatVersion = 2

// formerThemes are the values of the former colour scheme and the themes they stand for now.
var formerThemes = map[string]string{"auto": kittui.ThemeTerminal, "light": ThemeQatlasLight, "dark": ThemeQatlasDark}

// Schema is the schema of tui.yaml for the themes, the areas and the key table of the editor. It offers every
// navigation form of the kit, the tab line by default.
func Schema(themes, areas []string, keys *kittui.Keymap) kitprefs.Schema {
	return kitprefs.Schema{
		Themes: themes, Areas: areas, DefaultArea: DefaultStart, Keys: keys,
		Navigations: []string{kitprefs.NavigationTabs, kitprefs.NavigationPathLine, kitprefs.NavigationPathHeader,
			kitprefs.NavigationHeaderChoice},
		DefaultNavigation: kitprefs.NavigationTabs,
		Rewrite:           rewrite, WriteKeys: map[string]any{"format": formatVersion},
	}
}

// rewrite turns the earlier forms of the file into the current one before the kit checks a value.
func rewrite(raw map[string]any) {
	if theme, ok := raw["theme"].(string); ok {
		if current, former := formerThemes[theme]; former {
			raw["theme"] = current
		}
	}
	if format, _ := raw["format"].(int); raw["icons"] == kitprefs.IconsNone && format < formatVersion {
		raw["icons"] = kitprefs.IconsUnicode
	}
}

// Save writes what next changes from base over the preferences at path and returns what the file then holds, so
// two windows never undo each other's settings. It reads the file again first; where that is missing or cannot
// be read, next is written as it is. A key next binds that the file gave to another action meanwhile is a
// *kittui.BindingError, and nothing is written.
func Save(path string, base, next kitprefs.Prefs, schema kitprefs.Schema) (kitprefs.Prefs, error) {
	merged := next
	if stored, ok := load(path, schema); ok {
		merged = merge(stored, base, next)
	}
	if schema.Keys != nil {
		if _, errs := schema.Keys.Resolve(merged.Keys); len(errs) > 0 {
			return kitprefs.Prefs{}, errs[0]
		}
	}
	return merged, kitprefs.Save(path, merged, schema)
}

// load reads the preferences at path and reports whether there is a file that could be read as a whole.
func load(path string, schema kitprefs.Schema) (kitprefs.Prefs, bool) {
	if _, err := os.Stat(path); err != nil {
		return kitprefs.Prefs{}, false
	}
	stored, warnings := kitprefs.LoadWarnings(path, schema)
	broken := slices.ContainsFunc(warnings, func(w kitprefs.Warning) bool {
		return w.ID == kittui.TextPrefsUnreadable || w.ID == kittui.TextPrefsUnparsable
	})
	return stored, !broken
}

// merge puts the settings of the General form that next changes from base into stored, the keys one by one. The
// rest, such as the editor, stays as stored.
func merge(stored, base, next kitprefs.Prefs) kitprefs.Prefs {
	for _, f := range []struct {
		stored     *string
		base, next string
	}{
		{&stored.Theme, base.Theme, next.Theme}, {&stored.Start, base.Start, next.Start},
		{&stored.Icons, base.Icons, next.Icons}, {&stored.Language, base.Language, next.Language},
		{&stored.Navigation, base.Navigation, next.Navigation},
	} {
		if f.next != f.base {
			*f.stored = f.next
		}
	}
	if next.MouseEnabled != base.MouseEnabled {
		stored.MouseEnabled = next.MouseEnabled
	}
	keys := maps.Clone(stored.Keys)
	if keys == nil {
		keys = map[kittui.ActionID]string{}
	}
	for action := range base.Keys {
		if _, kept := next.Keys[action]; !kept {
			delete(keys, action)
		}
	}
	for action, key := range next.Keys {
		if was, bound := base.Keys[action]; !bound || was != key {
			keys[action] = key
		}
	}
	stored.Keys = keys
	if len(keys) == 0 {
		stored.Keys = nil
	}
	return stored
}
