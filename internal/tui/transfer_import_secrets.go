package tui

import (
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// importStoredSecretLines are the preview lines about secrets the target's stores already hold.
func (m *Model) importStoredSecretLines(plan *manage.ImportPlan) []string {
	var lines []string
	if list := plan.CredentialsTakeStoredSecret; len(list) > 0 {
		lines = append(lines, tr(tImLineTakesStored, m.redactor.Apply(strings.Join(list, ", "))))
	}
	if list := plan.CredentialsSecretUnchecked; len(list) > 0 {
		lines = append(lines, tr(tImLineUnchecked, m.redactor.Apply(strings.Join(list, ", "))))
	}
	return lines
}
