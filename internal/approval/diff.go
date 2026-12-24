package approval

import (
	"slices"
	"sort"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// diff lists the fields of now that differ from what approved was given for, in a fixed order. catalog
// supplies the rename tables that let a renamed provider or tool read as a rename; nil knows none.
func diff(approved vault.Approval, now vault.Scope, id string, catalog config.ProviderCatalog) []FieldChange {
	before, after := approved.Scope.Normalized(), now.Normalized()
	var fields []FieldChange
	add := func(field, b, a string) {
		if b != a {
			fields = append(fields, FieldChange{Field: field, Before: b, After: a})
		}
	}
	switch {
	case before.Credential != after.Credential:
		add(FieldCredential, before.Credential, after.Credential)
	case approved.CredentialID != id:
		// Same name, another entry: the credential was removed from the vault and stored anew.
		fields = append(fields, FieldChange{Field: FieldCredential, Before: before.Credential,
			After: after.Credential + " (stored anew)"})
	}
	providerRenamed := false
	if before.Provider != after.Provider {
		providerRenamed = formerProvider(catalog, after.Provider, before.Provider)
		fields = append(fields, FieldChange{Field: FieldProvider, Before: before.Provider, After: after.Provider,
			IsRename: providerRenamed})
	}
	if before.Origin != after.Origin {
		// The comparison runs on the real values, since a changed password must be approved; only what is shown
		// is masked.
		b, a := OriginText(before.Origin), OriginText(after.Origin)
		fields = append(fields, FieldChange{Field: FieldOrigin, Before: b, After: a, CredentialsChanged: b == a})
	}
	fields = append(fields, addressFields(before, after)...)
	fields = append(fields, listFields(before, after, providerRenamed, catalog)...)
	add(FieldState, StateText(before.Disabled), StateText(after.Disabled))
	add(FieldActiveUntil, ActiveUntilText(before.ActiveUntil), ActiveUntilText(after.ActiveUntil))
	add(FieldServiceAccount, ServiceAccountText(before.ServiceAccount), ServiceAccountText(after.ServiceAccount))
	return fields
}

// listFields lists the changed list fields of the scope, in their fixed order.
func listFields(before, after vault.Scope, providerRenamed bool, catalog config.ProviderCatalog) []FieldChange {
	var fields []FieldChange
	// addList records a change of a list field. mode is true when one side is a mode rather than a list, which
	// stays readable only as before and after, as does a list whose text changed without a different entry.
	addList := func(field string, mode bool, b, a []string, bText, aText string, renamed ...Rename) {
		if bText == aText {
			return
		}
		change := FieldChange{Field: field, Before: bText, After: aText}
		if !mode {
			if len(renamed) > 0 {
				change.Renamed = renamed
				b, a = withoutRenamed(b, a, renamed)
			}
			change.Added, change.Removed, change.Kept = setDiff(b, a)
			if !change.IsListChange() {
				change.Kept = nil
			}
		}
		fields = append(fields, change)
	}
	addList(FieldEffects, false, before.Effects, after.Effects,
		list(before.Effects), list(after.Effects))
	addList(FieldTargets, false, before.Targets, after.Targets, list(before.Targets), list(after.Targets))
	addList(FieldExclude, false, before.Exclude, after.Exclude, list(before.Exclude), list(after.Exclude))
	var renamedTools []Rename
	if before.Tools != nil && after.Tools != nil && (before.Provider == after.Provider || providerRenamed) {
		renamedTools = renamedEntries(catalog, after.Provider, before.Tools, after.Tools)
	}
	addList(FieldTools, (before.Tools == nil) != (after.Tools == nil), before.Tools, after.Tools,
		tools(before.Tools), tools(after.Tools), renamedTools...)
	addList(FieldTemporaryTools, false, TemporaryItems(before.TemporaryTools), TemporaryItems(after.TemporaryTools),
		TemporaryText(before.TemporaryTools), TemporaryText(after.TemporaryTools))
	addList(FieldPaths, (len(before.Paths) == 0) != (len(after.Paths) == 0), before.Paths, after.Paths,
		PathsText(before.Paths), PathsText(after.Paths))
	beforeFiles, afterFiles := FileItems(before.FilesRead, before.FilesWrite), FileItems(after.FilesRead, after.FilesWrite)
	addList(FieldFiles, (len(beforeFiles) == 0) != (len(afterFiles) == 0), beforeFiles, afterFiles,
		FilesText(before.FilesRead, before.FilesWrite), FilesText(after.FilesRead, after.FilesWrite))
	addList(FieldForward, false, ForwardItems(before.Forward), ForwardItems(after.Forward),
		ForwardText(before.Forward), ForwardText(after.Forward))
	addList(FieldCACertificates, false, before.CACertificates, after.CACertificates,
		list(before.CACertificates), list(after.CACertificates))
	return fields
}

// formerProvider reports whether the provider current lists former among its earlier IDs.
func formerProvider(catalog config.ProviderCatalog, current, former string) bool {
	if catalog == nil || current == former {
		return false
	}
	metadata, ok := catalog.ProviderMetadata(current)
	return ok && slices.Contains(metadata.FormerIDs, former)
}

// renamedEntries pairs each approved tool that the current provider's rename table maps to a tool configured
// now, and that the approval did not already hold, sorted by the old ID.
func renamedEntries(catalog config.ProviderCatalog, provider string, before, after []string) []Rename {
	if catalog == nil {
		return nil
	}
	metadata, ok := catalog.ProviderMetadata(provider)
	if !ok {
		return nil
	}
	var out []Rename
	for _, old := range before {
		current, mapped := metadata.RenamedTools[old]
		if mapped && slices.Contains(after, current) && !slices.Contains(before, current) &&
			!slices.ContainsFunc(out, func(r Rename) bool { return r.Old == old || r.New == current }) {
			out = append(out, Rename{Old: old, New: current})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Old < out[j].Old })
	return out
}

// withoutRenamed drops the renamed entries from both lists, so they are neither added, removed, nor kept.
func withoutRenamed(before, after []string, renamed []Rename) (b, a []string) {
	for _, value := range before {
		if !slices.ContainsFunc(renamed, func(r Rename) bool { return r.Old == value }) {
			b = append(b, value)
		}
	}
	for _, value := range after {
		if !slices.ContainsFunc(renamed, func(r Rename) bool { return r.New == value }) {
			a = append(a, value)
		}
	}
	return b, a
}

// setDiff splits two lists into what only after holds, what only before holds, and what both hold, each
// sorted and without duplicates.
func setDiff(before, after []string) (added, removed, kept []string) {
	inBefore := make(map[string]bool, len(before))
	for _, value := range before {
		inBefore[value] = true
	}
	inAfter := make(map[string]bool, len(after))
	for _, value := range after {
		inAfter[value] = true
	}
	for value := range inAfter {
		if inBefore[value] {
			kept = append(kept, value)
		} else {
			added = append(added, value)
		}
	}
	for value := range inBefore {
		if !inAfter[value] {
			removed = append(removed, value)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	sort.Strings(kept)
	return added, removed, kept
}
