package tui

// approvalsMissingNote is the note under the Approvals list while the vault holds no approvals at all (see
// vault.Vault.ApprovalsMissing), so that a person approves its connections again; empty otherwise.
func (m *Model) approvalsMissingNote() string {
	if !m.vaultRead().noneKept() {
		return ""
	}
	return m.hint(tr(tApprovalsMissing))
}
