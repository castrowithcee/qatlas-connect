package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/spf13/cobra"
)

// The reasons a connection stays open for, as 'vault approve --output json' and the text output give them.
var certificateReasons = map[manage.CertificateVerdict]string{
	manage.CertificatesUnread:        "the device could not be reached, so its certificate was not checked",
	manage.CertificatesOther:         "the device does not match the stored certificate",
	manage.CertificatesExpired:       "the certificate of the device has expired",
	manage.CertificatesNotYetValid:   "the certificate of the device is not valid yet",
	manage.CertificatesWrongName:     "the certificate of the device was not made for this address",
	manage.CertificatesUnusable:      "the certificate of the device cannot be used",
	manage.CertificatesPublicAddress: "the address is not only in your own network",
	manage.CertificatesNotNeeded:     "the device is trusted anyway, so the extra certificate is not needed",
	manage.CertificatesPlainHTTP:     "the address uses http, so no certificate is checked at all",
}

const newAddressReason = "the new address was not confirmed"

// certificateNextStep says what a person does about verdict.
func certificateNextStep(verdict manage.CertificateVerdict) string {
	switch verdict {
	case manage.CertificatesPublicAddress:
		return "check it under Approvals in 'qconnect tui'"
	case manage.CertificatesNotNeeded:
		return "remove the extra certificate from the service in 'qconnect tui', then approve under Approvals"
	case manage.CertificatesUnread:
		return "switch the device on, then run 'qconnect vault approve' again"
	case manage.CertificatesPlainHTTP:
		return "use an https address for the service or remove its certificate"
	}
	return "test the connection in 'qconnect tui'"
}

// certificateCheckLines names the addresses whose certificate passed, then every connection left open.
func certificateCheckLines(redactor *redact.Redactor, checks []manage.CertificateCheck) []string {
	var passed, lines []string
	for _, check := range checks {
		if check.Passed() {
			passed = append(passed, redactor.Apply(check.Address))
			continue
		}
		for _, name := range check.Connections {
			lines = append(lines, fmt.Sprintf("%s stays open (%s): %s; next: %s", redactor.Apply(name),
				redactor.Apply(check.Address), certificateReasons[check.Verdict], certificateNextStep(check.Verdict)))
		}
	}
	if len(passed) > 0 {
		lines = append([]string{"checked the certificate at " + strings.Join(passed, ", ")}, lines...)
	}
	return lines
}

type leftOpenDocument struct {
	Connection string `json:"connection"`
	Reason     string `json:"reason"`
}

// approveAllSelection is which of open 'vault approve' without --connection approves: not one whose extra
// certificates did not pass the check, and one that sends a secret to a new address (see
// manage.AsksForAddress) only after a yes to it. It writes what it leaves open to out and doc.
func approveAllSelection(ctx context.Context, out io.Writer, redactor *redact.Redactor, cfg *config.Config,
	v *vault.Vault, open []approval.Change, doc *vaultApproveDocument) ([]string, error) {
	approvals, err := v.Approvals()
	if err != nil {
		return nil, err
	}
	checks := manage.CheckCertificates(ctx, cfg, open)
	for _, line := range certificateCheckLines(redactor, checks) {
		fmt.Fprintln(out, line)
	}
	for _, check := range checks {
		if check.Passed() {
			continue
		}
		for _, name := range check.Connections {
			doc.LeftOpen = append(doc.LeftOpen, leftOpenDocument{Connection: redactor.Apply(name),
				Reason: certificateReasons[check.Verdict]})
		}
	}
	held := manage.HeldByCertificates(checks)
	// One question per service address as configured, all of them together where a service has several, however
	// many connections send a secret there.
	var addresses []string
	asked := map[string][]approval.Change{}
	for _, change := range open {
		if !held[change.Connection] && manage.AsksForAddress(approvals, change) {
			key := change.After.AddressKey()
			if _, ok := asked[key]; !ok {
				addresses = append(addresses, key)
			}
			asked[key] = append(asked[key], change)
		}
	}
	for _, key := range addresses {
		if confirmNewAddress(redactor, asked[key]) {
			continue
		}
		for _, change := range asked[key] {
			name := redactor.Apply(change.Connection)
			fmt.Fprintf(out, "%s stays open: %s\n", name, newAddressReason)
			doc.LeftOpen = append(doc.LeftOpen, leftOpenDocument{Connection: name, Reason: newAddressReason})
			held[change.Connection] = true
		}
	}
	var selected []string
	for _, change := range open {
		if !held[change.Connection] {
			selected = append(selected, change.Connection)
		}
	}
	return selected, nil
}

// confirmNewAddress asks on the terminal about the addresses all of changes share, naming them and every
// connection that would send a secret there, so that the question stands on its own beside the JSON output;
// anything but yes is no.
func confirmNewAddress(redactor *redact.Redactor, changes []approval.Change) bool {
	names := make([]string, len(changes))
	for i, change := range changes {
		names[i] = change.Connection
		for _, field := range change.Fields {
			switch {
			case !field.IsAddress():
			case field.CredentialsChanged:
				names[i] += " (changed credentials in the address)"
			case field.Purpose != "":
				names[i] += " (" + field.Field + " before: " + field.Before + ")"
			default:
				names[i] += " (before: " + field.Before + ")"
			}
		}
	}
	ok, err := readVaultConfirm(fmt.Sprintf("approve the new address %s for %s? [y/N] ",
		redactor.Apply(approval.AddressesText(changes[0].After)), redactor.Apply(strings.Join(names, ", "))))
	return err == nil && ok
}

// approveNamed approves the named connections of cfg and writes the outcome to out and doc. No name approves
// nothing, where approval.Approve would take it to mean every open connection.
func approveNamed(c *cobra.Command, opts *Options, cfg *config.Config, v *vault.Vault, names []string,
	out io.Writer, doc *vaultApproveDocument) error {
	if len(names) == 0 {
		return nil
	}
	approved, warning, err := approval.Approve(contextOrBackground(c.Context()), cfg, v, names)
	if err != nil {
		return classifyUserError(err)
	}
	if warning != "" {
		fmt.Fprintf(c.ErrOrStderr(), "qconnect: warning: %s\n", warning)
	}
	if len(approved) > 0 {
		fmt.Fprintf(out, "approved %d %s: %s\n", len(approved),
			plural(len(approved), "connection", "connections"), redactAll(opts.Redactor, approved))
		doc.Approved = redactEach(opts.Redactor, approved)
	}
	return nil
}
