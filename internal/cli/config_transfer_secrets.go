package cli

import (
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// storedSecretsDocument is the part of an importDocument about secrets the target's stores already hold.
type storedSecretsDocument struct {
	CredentialsTakeStoredSecret []string `json:"credentials_take_stored_secret"`
	CredentialsSecretUnchecked  []string `json:"credentials_secret_unchecked"`
}

func storedSecretsOf(r *redact.Redactor, plan *manage.ImportPlan) storedSecretsDocument {
	return storedSecretsDocument{
		CredentialsTakeStoredSecret: redactEach(r, plan.CredentialsTakeStoredSecret),
		CredentialsSecretUnchecked:  redactEach(r, plan.CredentialsSecretUnchecked),
	}
}

func writeImportStoredSecrets(out io.Writer, opts *Options, plan *manage.ImportPlan) {
	if len(plan.CredentialsTakeStoredSecret) > 0 {
		fmt.Fprintf(out, "  takes over the secret already stored here: %s\n",
			redactAll(opts.Redactor, plan.CredentialsTakeStoredSecret))
	}
	if len(plan.CredentialsSecretUnchecked) > 0 {
		fmt.Fprintf(out, "  could not check for a stored secret: %s\n",
			redactAll(opts.Redactor, plan.CredentialsSecretUnchecked))
	}
}
