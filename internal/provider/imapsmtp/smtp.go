package imapsmtp

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const (
	// notSent ends the failure of every step that precedes the end of the DATA transfer: the server never got
	// the terminating dot, so it cannot have accepted the message.
	notSent = "; the message was not sent"
	// maybeSent ends the failure of the step that ends the DATA transfer when the answer is unclear.
	maybeSent = "; the message may have been sent, check the Sent folder and ask the recipients before sending it " +
		"again; it is never repeated automatically"
)

// dialSMTP opens the transport connection of the submission and returns the TLS configuration for a switch
// with STARTTLS.
func (s *Service) dialSMTP(ctx context.Context, trust provider.Trust) (net.Conn, *tls.Config, error) {
	if s.DialSMTP != nil {
		return s.DialSMTP(ctx, trust)
	}
	conn, err := s.SMTP.dial(ctx, trust)
	return conn, s.SMTP.tlsConfig(ctx, trust), err
}

// outgoing is a message ready to be sent: the bytes without any Bcc header, the envelope sender, and every
// envelope recipient.
type outgoing struct {
	raw         []byte
	from        string
	rcpts       []string
	messageID   string
	attachments []DraftAttachment
	// draftKept marks a message that came from a draft, which stays where it is.
	draftKept bool
}

// timeout is the time the transfer may take: longer for a message that carries a large attachment.
func (m *outgoing) timeout() time.Duration {
	if len(m.raw) > draftTransferBytes {
		return transferTimeout
	}
	return defaultTimeout
}

// loginAuth is AUTH LOGIN, offered by servers that do not advertise PLAIN. Like smtp.PlainAuth it refuses to
// start on a connection without TLS.
type loginAuth struct{ user, password string }

func (a loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS {
		return "", nil, errors.New("the connection is not encrypted")
	}
	return "LOGIN", nil, nil
}

func (a loginAuth) Next(challenge []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(string(challenge))) {
	case "username:":
		return []byte(a.user), nil
	case "password:":
		return []byte(a.password), nil
	}
	return nil, errors.New("unexpected challenge")
}

// smtpOriginal keeps the server's reply code and text apart from Qatlas' message.
func smtpOriginal(r *textproto.Error) *provider.Original {
	return &provider.Original{Entries: []provider.OriginalEntry{{Code: strconv.Itoa(r.Code), Message: r.Msg}}}
}

// smtpFailure normalises a failure of the submission. A reply code decides the class; the message never
// carries the server's text, which travels separately in Original. step says what was refused. suffix always
// ends the message.
func (s *Service) smtpFailure(op string, err error, step, suffix string) error {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		var class provider.Class
		var message string
		switch {
		case reply.Code == 530 || reply.Code == 534 || reply.Code == 535 || reply.Code == 454:
			class, message = provider.ClassAuth, s.rejectedLogin()
		case reply.Code == 421:
			class, message = provider.ClassUnreachable, s.Name+" closed the connection"
		default:
			class, message = provider.ClassProviderError, s.Name+" refused "+step
		}
		return &provider.Error{Class: class, Op: op, Message: message + suffix,
			Original: smtpOriginal(reply)}
	}
	failed := provider.Transport(op, s.Name, err)
	failed.Message += suffix
	return failed
}

// smtpSend submits the message over one connection: greeting, EHLO, STARTTLS unless the connection began with
// TLS, AUTH, MAIL FROM, RCPT TO for every recipient, and exactly one DATA transfer. It never retries. Every
// failure before the terminating dot of DATA means the message was not sent; a refusal by reply code after it
// means the server declined the message; any other failure after it leaves the outcome unknown and says so.
func (c *Client) smtpSend(ctx context.Context, op string, msg *outgoing, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, closeSubmission, err := c.submission(ctx, op)
	if err != nil {
		return err
	}
	defer closeSubmission()
	return c.smtpTransfer(op, client, msg)
}

// submission opens the connection to the sending server and logs in. The returned function closes it.
func (c *Client) submission(ctx context.Context, op string) (*smtp.Client, func(), error) {
	conn, tlsCfg, err := c.service.dialSMTP(ctx, c.trust)
	if err != nil {
		c.dialFault(err)
		return nil, nil, c.service.smtpFailure(op, provider.TLSError(ctx, c.trust, err), "the connection", notSent)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	closer := func() {
		stop()
		_ = conn.Close()
	}
	if tlsCfg == nil {
		tlsCfg = provider.TLSConfig(ctx, c.trust, c.service.SMTP.Host, c.service.SMTP.Addr())
	}
	client, err := smtp.NewClient(conn, c.service.SMTP.Host)
	if err != nil {
		closer()
		return nil, nil, c.service.smtpFailure(op, err, "the connection", notSent)
	}
	closeAll := func() {
		_ = client.Close()
		closer()
	}
	if err := c.smtpLogin(ctx, op, client, tlsCfg); err != nil {
		closeAll()
		return nil, nil, err
	}
	return client, closeAll, nil
}

// smtpLogin greets the server, switches to TLS, and logs in. No credential leaves before TLS is verified.
func (c *Client) smtpLogin(ctx context.Context, op string, client *smtp.Client, tlsCfg *tls.Config) error {
	if err := client.Hello("localhost"); err != nil {
		return c.service.smtpFailure(op, err, "the greeting", notSent)
	}
	if _, encrypted := client.TLSConnectionState(); !encrypted {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			c.fault = FaultEncryption
			return provider.Fail(op, c.service.Name+" did not offer STARTTLS, so no credential was sent"+notSent)
		}
		if err := client.StartTLS(tlsCfg); err != nil {
			return c.service.smtpFailure(op, provider.TLSError(ctx, c.trust, err), "STARTTLS", notSent)
		}
	}
	ok, params := client.Extension("AUTH")
	if !ok {
		c.fault = FaultLogin
		return provider.Fail(op, c.service.Name+" offered no authentication"+notSent)
	}
	var auth smtp.Auth
	switch mechanisms := " " + strings.ToUpper(params) + " "; {
	case strings.Contains(mechanisms, " PLAIN "):
		auth = smtp.PlainAuth("", c.loginName(), c.password, c.service.SMTP.Host)
	case strings.Contains(mechanisms, " LOGIN "):
		auth = loginAuth{user: c.loginName(), password: c.password}
	default:
		c.fault = FaultLogin
		return provider.Fail(op, c.service.Name+" offers neither AUTH PLAIN nor AUTH LOGIN"+notSent)
	}
	if err := client.Auth(auth); err != nil {
		return c.service.smtpFailure(op, err, "the login", notSent)
	}
	return nil
}

// smtpTransfer names the envelope and transfers the message once.
func (c *Client) smtpTransfer(op string, client *smtp.Client, msg *outgoing) error {
	if err := client.Mail(msg.from); err != nil {
		return c.service.smtpFailure(op, err, "the sender address", notSent)
	}
	for _, rcpt := range msg.rcpts {
		if err := client.Rcpt(rcpt); err != nil {
			return c.service.smtpFailure(op, err, "a recipient address", notSent)
		}
	}
	data, err := client.Data()
	if err != nil {
		return c.service.smtpFailure(op, err, "the message transfer", notSent)
	}
	if _, err := data.Write(msg.raw); err != nil {
		return c.service.smtpFailure(op, err, "the message transfer", notSent)
	}
	// From here on the terminating dot may have reached the server.
	if err := data.Close(); err != nil {
		var reply *textproto.Error
		if errors.As(err, &reply) && reply.Code >= 400 && reply.Code < 600 {
			if reply.Code == 421 {
				return c.service.smtpFailure(op, err, "the message", maybeSent)
			}
			return &provider.Error{Class: provider.ClassProviderError, Op: op,
				Message:  c.service.Name + " refused the message after receiving it; the message was not sent",
				Original: smtpOriginal(reply)}
		}
		return c.service.smtpFailure(op, err, "the message", maybeSent)
	}
	_ = client.Quit()
	return nil
}
