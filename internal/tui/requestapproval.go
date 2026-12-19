package tui

import "github.com/castrowithcee/qatlas-connect/internal/manage"

// requestApprovalNote says before accepting whether the change is approved in the same step, "" when
// nothing is approved at all. It promises the approval only when the connection is known not to be open.
func requestApprovalNote(p manage.RequestPreview) string {
	switch {
	case !p.ApprovalExpected:
		return ""
	case p.Prior == manage.PriorOpen:
		return tr(tRequestApprovalOpenNow)
	case p.Prior == manage.PriorUnknown:
		return tr(tRequestApprovalMaybe)
	}
	return tr(tRequestApprovalExpected)
}

// requestApprovalStatus is the part of the status that tells what happened to the approval.
func requestApprovalStatus(res manage.RequestDecisionResult) string {
	switch {
	case res.Approval.State == manage.ApprovalGranted:
		return tr(tRequestApproved)
	case res.Approval.State == manage.ApprovalStaysOpen && res.Approval.OpenBefore:
		return tr(tRequestApprovalWasOpen)
	case res.Approval.State == manage.ApprovalStaysOpen:
		return tr(tRequestApprovalOpen, res.Connection)
	}
	return ""
}
