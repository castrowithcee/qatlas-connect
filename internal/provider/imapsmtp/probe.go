package imapsmtp

import (
	"context"
	"crypto/tls"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// Fault says what kept a server from being used.
type Fault string

const (
	FaultUnreachable Fault = "unreachable" // no answer at the address
	FaultCertificate Fault = "certificate" // the certificate or the TLS handshake was not accepted
	FaultEncryption  Fault = "encryption"  // the server does not offer the chosen encryption
	FaultLogin       Fault = "login"       // the server did not take the login
	FaultRefused     Fault = "refused"     // the server answered and refused
)

// dialFault notes a server that answers in plain text where TLS was expected from the start.
func (c *Client) dialFault(err error) {
	var plain tls.RecordHeaderError
	if errors.As(err, &plain) {
		c.fault = FaultEncryption
	}
}

// faultOf reads the Fault of a failed probe.
func (c *Client) faultOf(err error) Fault {
	if c.fault != "" {
		return c.fault
	}
	var providerErr *provider.Error
	if !errors.As(err, &providerErr) {
		return FaultRefused
	}
	switch providerErr.Class {
	case provider.ClassTLS:
		return FaultCertificate
	case provider.ClassAuth:
		return FaultLogin
	case provider.ClassUnreachable, provider.ClassTimeout:
		return FaultUnreachable
	}
	return FaultRefused
}

// ProbeReceive logs in on the receiving server and lists the INBOX name; it changes nothing.
func (c *Client) ProbeReceive(ctx context.Context) (Fault, error) {
	const op = "test connection"
	c.fault = ""
	conn, err := c.connect(ctx, op)
	if err == nil {
		defer conn.close()
		if _, err = conn.client.List("", "INBOX", nil).Collect(); err != nil {
			err = c.service.failure(op, err)
		}
	}
	if err != nil {
		return c.faultOf(err), err
	}
	return "", nil
}

// ProbeSend logs in on the sending server and leaves; no envelope and no message is sent.
func (c *Client) ProbeSend(ctx context.Context) (Fault, error) {
	const op = "test connection"
	c.fault = ""
	ctx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()
	client, closeSubmission, err := c.submission(ctx, op)
	if err != nil {
		return c.faultOf(err), err
	}
	defer closeSubmission()
	_ = client.Quit()
	return "", nil
}
