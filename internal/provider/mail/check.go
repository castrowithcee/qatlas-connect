package mail

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/imapsmtp"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var faultTexts = map[imapsmtp.Fault]string{
	imapsmtp.FaultUnreachable: "it cannot be reached; check the host name, the port, and the encryption",
	imapsmtp.FaultCertificate: "its certificate is not accepted",
	imapsmtp.FaultEncryption:  "it does not offer the chosen encryption",
	imapsmtp.FaultLogin:       "it does not accept the login; check the user name and the password",
	imapsmtp.FaultRefused:     "it refused the connection",
}

func classOf(err error) provider.Class {
	var providerErr *provider.Error
	if errors.As(err, &providerErr) {
		return providerErr.Class
	}
	return ""
}

// stopped is a test that ended before any server was asked.
func stopped(err error) (provider.Class, error) {
	if class := classOf(err); class != "" {
		return class, nil
	}
	return "", err
}

// TestConnection logs in on both servers and sends nothing. A *provider.TestFailure names every server that
// failed. Its class is that of the first one, but tls wins, so the question about an own device is not lost.
func TestConnection(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor) (provider.Class, error) {
	service, err := serviceFor(resolved)
	if err != nil {
		return stopped(err)
	}
	client, err := service.Open(ctx, resolved, secrets, red)
	if err != nil {
		return stopped(err)
	}
	var class provider.Class
	var failed []string
	for i, probe := range []func(context.Context) (imapsmtp.Fault, error){client.ProbeReceive, client.ProbeSend} {
		probeCtx, cancel := ctx, context.CancelFunc(func() {})
		// A receiving server that never answers must leave time to ask the sending one.
		if deadline, ok := ctx.Deadline(); ok && i == 0 {
			probeCtx, cancel = context.WithTimeout(ctx, time.Until(deadline)/2)
		}
		fault, err := probe(probeCtx)
		cancel()
		if err == nil {
			continue
		}
		if got := cmp.Or(classOf(err), provider.ClassProviderError); class == "" || got == provider.ClassTLS {
			class = got
		}
		failed = append(failed, addresses[i].Label+" failed: "+faultTexts[fault])
	}
	if failed == nil {
		return provider.ClassOK, nil
	}
	return class, &provider.TestFailure{Class: class, Text: strings.Join(failed, ". ")}
}
