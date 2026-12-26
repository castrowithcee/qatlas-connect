package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func newConfigCertificatesCommand(opts *Options, reg *capability.Registry) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "certificates",
		Short: "Show, set, or remove the CA certificates a service is trusted with",
		Long: "A service can carry CA certificates, PEM text of type CERTIFICATE, that its address is trusted with\n" +
			"besides the operating system's. A connection with a credential in the encrypted vault trusts\n" +
			"nothing else: the certificates of SSL_CERT_FILE and SSL_CERT_DIR do not count for it. The\n" +
			"certificates are part of the approval of every connection of the service, so setting, changing, or\n" +
			"removing them leaves those connections open until 'qconnect vault approve' approves them.\n\n" +
			"For a device of your own you need no file: test its connection in 'qconnect tui', which reads the\n" +
			"certificate and asks whether the device is yours. A yes trusts it and approves the connections.\n\n" +
			"'set' and 'remove' run only from an interactive terminal and, where the vault is encrypted, ask for\n" +
			"its passphrase first, like every management command; an agent never sets certificates. Without a\n" +
			"terminal they fail as admin-required. 'show' changes nothing.",
		Args: noArgs,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	show := &cobra.Command{
		Use:   "show <service>",
		Short: "List the CA certificates of a service with subject, issuer, expiry, and SHA-256",
		Long: "Lists each certificate of the service: subject, issuer, not_after, and sha256, the digest an\n" +
			"approval binds. A service without certificates lists none.",
		Args: exactlyOneArg("service"),
		RunE: func(c *cobra.Command, args []string) error { return showCertificates(c, opts, reg, args[0]) },
	}
	set := &cobra.Command{
		Use:   "set <service> <file|->",
		Short: "Set the CA certificates of a service from a PEM file or standard input",
		Long: "Replaces the CA certificates of the service with the PEM text of the file, or of standard input\n" +
			"for '-'. Only PEM blocks of type CERTIFICATE are taken, at most 64 KiB and 16 certificates; a\n" +
			"private key is refused without echoing it. The connections of the service stay open until they are\n" +
			"approved (see 'qconnect config certificates').",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return newSyntaxError(fmt.Errorf("expected the service and a PEM file or -, got %d arguments", len(args)))
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error { return writeCertificates(c, opts, reg, args[0], args[1]) },
	}
	remove := &cobra.Command{
		Use:   "remove <service>",
		Short: "Remove the CA certificates of a service",
		Long: "Removes the CA certificates of the service. Its connections stay open until they are approved (see\n" +
			"'qconnect config certificates').",
		Args: exactlyOneArg("service"),
		RunE: func(c *cobra.Command, args []string) error { return writeCertificates(c, opts, reg, args[0], "") },
	}
	cmd.AddCommand(show, set, remove)
	return cmd
}

func showCertificates(c *cobra.Command, opts *Options, reg *capability.Registry, name string) error {
	path, err := config.Path(opts.Config)
	if err != nil {
		return err
	}
	cfg, err := config.Load(path, reg)
	if err != nil {
		return classifyUserError(err)
	}
	service, ok := cfg.Services[name]
	if !ok {
		return &UsageError{&config.NotThereError{Kind: "service", Name: name}}
	}
	certs, err := config.DescribeCACertificates(service.CACertificates)
	if err != nil {
		return classifyUserError(fmt.Errorf("the certificates of service %s %w", name, err))
	}
	rows := make([]output.Row, len(certs))
	for i, cert := range certs {
		rows[i] = output.Row{"subject": cert.Subject, "issuer": cert.Issuer,
			"not_after": cert.NotAfter.UTC().Format("2006-01-02"), "sha256": cert.SHA256}
	}
	return emit(c, opts, output.Collection{Columns: []string{"subject", "issuer", "not_after", "sha256"}, Rows: rows})
}

// writeCertificates sets the certificates of service name to the text of source, a file or - for standard input,
// or removes them for an empty source. It needs the admin session, checked before anything is read.
func writeCertificates(c *cobra.Command, opts *Options, reg *capability.Registry, name, source string) error {
	proof, err := requireAdmin(opts)
	if err != nil {
		return err
	}
	pem := ""
	if source != "" {
		var err error
		if pem, err = readCertificates(c, source); err != nil {
			return err
		}
		if _, err := config.ParseCACertificates(pem); err != nil {
			return &UsageError{fmt.Errorf("the certificates %w", err)}
		}
	}
	path, err := config.Path(opts.Config)
	if err != nil {
		return err
	}
	store := config.NewStore(path, reg)
	v, err := vaultOf(opts)
	if err != nil {
		return err
	}
	svc := vaultService(opts, store, v)
	cfg, rev, err := svc.Load()
	if err != nil {
		return classifyUserError(err)
	}
	saved, err := svc.SetServiceCertificates(proof, cfg, rev, name, pem)
	if err != nil {
		var refused *manage.RefusedCertificatesError
		var missing *config.NotThereError
		if errors.As(err, &refused) || errors.As(err, &missing) {
			return &UsageError{err}
		}
		return classifyUserError(err)
	}
	if warning := withQatlasPrefix(saved.Warning); warning != "" {
		fmt.Fprintln(c.ErrOrStderr(), warning)
	}
	out := c.OutOrStdout()
	if pem == "" {
		fmt.Fprintf(out, "removed the certificates of service %s\n", name)
	} else {
		count := strings.Count(pem, "-----BEGIN ")
		fmt.Fprintf(out, "set %d certificate(s) for service %s\n", count, name)
	}
	switch saved.Check {
	case manage.ReleaseOpen:
		fmt.Fprintf(out, "waiting for approval: %s; approve them with 'qconnect vault approve'\n",
			redactAll(opts.Redactor, saved.Open))
	case manage.ReleaseLocked, manage.ReleaseUnchecked:
		fmt.Fprintln(out, "the approvals were not checked; 'qconnect vault approve' lists what waits for approval")
	}
	return nil
}

// readCertificates reads at most the size a service's certificates may have from a file or, for -, standard
// input, and refuses anything longer.
func readCertificates(c *cobra.Command, source string) (string, error) {
	in := c.InOrStdin()
	if source != "-" {
		f, err := os.Open(source)
		if err != nil {
			return "", &UsageError{fmt.Errorf("cannot read the certificates file: %w", err)}
		}
		defer f.Close()
		in = f
	}
	data, err := io.ReadAll(io.LimitReader(in, config.MaxCACertificatesSize+1))
	if err != nil {
		return "", &UsageError{errors.New("cannot read the certificates")}
	}
	if len(data) == 0 {
		return "", &UsageError{errors.New("no certificates were given")}
	}
	return string(data), nil
}

// writeCertificateChange says in one line what approving change means for the extra certificates of its
// service, and nothing where they stay as approved.
func writeCertificateChange(out io.Writer, redactor *redact.Redactor, change approval.Change) {
	if !change.UnconfirmedCertificates {
		return
	}
	address := redactor.Apply(approval.AddressesText(change.After))
	if len(change.After.CACertificates) == 0 {
		fmt.Fprintf(out, "  the extra certificates for %s were removed\n", address)
		return
	}
	issuers := make([]string, len(change.Certificates))
	for i, cert := range change.Certificates {
		issuers[i] = cert.Issuer
	}
	fmt.Fprintf(out, "  %s is trusted with extra certificates issued by: %s\n", address,
		redactor.Apply(strings.Join(issuers, " | ")))
}

type approvalCertificateDocument struct {
	Address  string `json:"address"`
	Issuer   string `json:"issuer"`
	NotAfter string `json:"not_after"`
	SHA256   string `json:"sha256"`
}

// approvalCertificatesJSON is writeCertificateChange for the JSON document.
func approvalCertificatesJSON(redactor *redact.Redactor, change approval.Change) []approvalCertificateDocument {
	if !change.UnconfirmedCertificates {
		return nil
	}
	var out []approvalCertificateDocument
	for _, cert := range change.Certificates {
		out = append(out, approvalCertificateDocument{Address: redactor.Apply(approval.AddressesText(change.After)),
			Issuer: redactor.Apply(cert.Issuer), NotAfter: cert.NotAfter.UTC().Format("2006-01-02"), SHA256: cert.SHA256})
	}
	return out
}
