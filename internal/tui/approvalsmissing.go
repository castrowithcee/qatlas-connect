package tui

// approvalsMissingNote is the note under the Approvals list while the vault holds no approvals at all (see
// vault.Vault.ApprovalsMissing), so that a person approves its connections again; empty otherwise.
func (m *Model) approvalsMissingNote() string {
	v := m.secrets.Vault()
	if v == nil {
		return ""
	}
	if missing, err := v.ApprovalsMissing(); err != nil || !missing {
		return ""
	}
	return m.hint(tr(tApprovalsMissing))
}
