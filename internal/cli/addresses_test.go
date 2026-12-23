package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// 'vault approve' names every address of a service with its purpose, in its list and in its question.
func TestApprovalTextNamesEveryAddress(t *testing.T) {
	red := &redact.Redactor{}
	const receive, before, after = "imaps://a.example.test:993", "smtps://a.example.test:465", "smtps://b.example.test:465"
	scope := vault.Scope{Addresses: []vault.ServiceAddress{{Purpose: "receive", Address: receive}, {Purpose: "send", Address: after}},
		CACertificates: []string{"aa11"}}
	moved := approval.Change{Connection: "work", After: scope, UnconfirmedCertificates: true, Fields: []approval.FieldChange{
		{Field: approval.AddressField("send"), Purpose: "send", Before: before, After: after}}}
	fresh := approval.Change{Connection: "work", New: true, After: scope}

	var text strings.Builder
	writeApprovalChange(&text, red, moved, approval.Origin{})
	if got := text.String(); !strings.Contains(got, "address send  "+before+" -> "+after) ||
		!strings.Contains(got, "receive "+receive+", send "+after+" is trusted with extra certificates") {
		t.Errorf("changed connection:\n%s", got)
	}
	text.Reset()
	writeApprovalChange(&text, red, fresh, approval.Origin{})
	if got := text.String(); !strings.Contains(got, "address  receive "+receive+", send "+after) {
		t.Errorf("new connection:\n%s", got)
	}
	if got := approvalChangeJSON(red, fresh, approval.Origin{}).Address; got != "receive "+receive+", send "+after {
		t.Errorf("address in the document = %q", got)
	}
	var asked string
	withVaultConfirm(t, func(question string) (bool, error) { asked = question; return true, nil })
	if !confirmNewAddress(red, []approval.Change{moved}) || !strings.Contains(asked, receive) ||
		!strings.Contains(asked, after) || !strings.Contains(asked, "address send before: "+before) {
		t.Errorf("question = %q, want both addresses and the former one", asked)
	}
}
