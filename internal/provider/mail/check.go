package mail

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/imapsmtp"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// ServerError says which server of a connection failed and why. It carries no server text and no credential.
type ServerError struct {
	Purpose string // "receive" or "send"
	Fault   imapsmtp.Fault
	Class   provider.Class
}

var faultTexts = map[imapsmtp.Fault]string{
	imapsmtp.FaultUnreachable: "it cannot be reached; check the host name, the port, and the encryption",
	imapsmtp.FaultCertificate: "its certificate is not accepted",
	imapsmtp.FaultEncryption:  "it does not offer the chosen encryption",
	imapsmtp.FaultLogin:       "it does not accept the login; check the user name and the password",
	imapsmtp.FaultRefused:     "it refused the connection",
}

func (e *ServerError) Error() string {
	server := "the server to receive"
	if e.Purpose == purposeSend {
		server = "the server to send"
	}
	return server + " failed: " + faultTexts[e.Fault]
}

// Check logs in on both servers, the receiving one first, and sends nothing. The first failure ends it: a
// *ServerError for a server, else the error that stopped the check before any server was reached.
func Check(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor) error {
	service, err := serviceFor(resolved)
	if err != nil {
		return err
	}
	client, err := service.Open(ctx, resolved, secrets, red)
	if err != nil {
		return err
	}
	for _, probe := range []struct {
		purpose string
		run     func(context.Context) (imapsmtp.Fault, error)
	}{{purposeReceive, client.ProbeReceive}, {purposeSend, client.ProbeSend}} {
		if fault, err := probe.run(ctx); err != nil {
			class := classOf(err)
			if class == "" {
				class = provider.ClassProviderError
			}
			return &ServerError{Purpose: probe.purpose, Fault: fault, Class: class}
		}
	}
	return nil
}

func classOf(err error) provider.Class {
	var providerErr *provider.Error
	if errors.As(err, &providerErr) {
		return providerErr.Class
	}
	return ""
}

// TestConnection is Check as the core reads it: the class of the first failure.
func TestConnection(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor) (provider.Class, error) {
	err := Check(ctx, resolved, secrets, red)
	var failed *ServerError
	switch {
	case err == nil:
		return provider.ClassOK, nil
	case errors.As(err, &failed):
		return failed.Class, nil
	case classOf(err) != "":
		return classOf(err), nil
	}
	return "", err
}
