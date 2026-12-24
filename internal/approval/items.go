package approval

import "github.com/castrowithcee/qatlas-connect/internal/vault"

// ListItems are the entries of a list field of s, one item each, or nil for any other field and without a
// scope.
func ListItems(field string, s *vault.Scope) []string {
	if s == nil {
		return nil
	}
	switch field {
	case FieldEffects:
		return s.Effects
	case FieldTargets:
		return s.Targets
	case FieldExclude:
		return s.Exclude
	case FieldTools:
		return s.Tools
	case FieldTemporaryTools:
		return TemporaryItems(s.TemporaryTools)
	case FieldPaths:
		return s.Paths
	case FieldFiles:
		return FileItems(s.FilesRead, s.FilesWrite)
	case FieldForward:
		return ForwardItems(s.Forward)
	}
	return nil
}
