// Package imapsmtp implements access to one mailbox over IMAP and SMTP for every provider that offers one. It
// holds the connection, the login, the checks of the connection's scope, the tools with their texts and schemas,
// and their handlers; a provider describes its name in a Variant and its servers in a Service.
//
// Every connection uses TLS with certificate and host name verification, from its start or by a mandatory
// STARTTLS as the Server says; no credential leaves before. The servers come from the Service alone, never
// from an argument of a tool; only tests replace the dialers, see Service.DialIMAP.
//
// A connection binds exactly one mailbox (mailbox/ADDRESS), plus optional allow-lists of folders and sender
// addresses (sender/ADDRESS). folder/PATH is the folder with its subfolders, folder/PATH/* its subfolders
// without the folder itself. Without a folder list every folder of the mailbox is reachable; a folder outside a
// configured list is refused before any secret is read and before any network access, and the refusal never
// names the folder that is allowed. Whether a name is a subfolder depends on the server's hierarchy
// delimiter, so a name that only begins with a target's name is decided after login. The sender list is applied
// locally to the parsed From address of every message; an IMAP SEARCH on its own is never trusted for it.
//
// A Service with NamedFolders also admits trash/PATH, drafts/PATH, and sent/PATH, which name the folder of a task.
// A named folder goes before the mark of the server, is proven to exist and be selectable before a change, and
// widens nothing.
//
// A connection may also exclude folders, in the same two forms, and sender addresses (sender/ADDRESS), and an
// exclusion always wins: folder/PATH as target with folder/PATH/* as exclusion reaches exactly that folder. An
// excluded folder behaves like a folder without IMAP rights and is left out of the folder listing; a message
// from an excluded sender behaves like a UID that does not exist and is left out of a listing. An exclusion is
// applied locally, a server-side NOT FROM is never sent, and no refusal names a folder, an address, or an
// exclusion. A special-use folder that is excluded is refused like one outside the targets.
//
// A folder is opened with EXAMINE for every read, so a read cannot change a message's \Seen flag. Envelopes
// are fetched with ENVELOPE and BODYSTRUCTURE, and content only with BODY.PEEK[part], none of which ever
// marks a message seen. A part is addressed only by a part number taken from the message's own
// BODYSTRUCTURE, never by a section that comes from an argument. A UID is meaningful only together
// with its folder and the folder's UIDVALIDITY: every listing names both, and a later request that refers to
// a UID must repeat the UIDVALIDITY, which must still match.
//
// A change opens its folder with SELECT, compares the UIDVALIDITY, and reads the message through the sender
// list before it sends exactly one changing request: STORE, UID MOVE, or, for expunge, the \Deleted mark of
// that one UID followed by UID EXPUNGE for the same UID. Both the source folder and a
// destination folder must be inside the folder targets. The trash folder is the one folder the server marks
// with the SPECIAL-USE attribute \Trash and is never guessed by name. A server without MOVE or UIDPLUS is
// refused instead of falling back to COPY and a folder-wide EXPUNGE. A change whose outcome is unknown (timeout, dropped connection, unreadable answer) is
// never repeated; the error says it may have been applied.
//
// A Variant with ManageFolders also creates, renames, and deletes folders and copies a message, each with one
// request. A rename or delete reads the whole folder tree first and refuses INBOX, the trash, drafts, and Sent
// folders, their parents, and any folder above one the connection may not change.
//
// A draft is built from typed fields only (recipients as plain addresses, subject, text, and attachments from a
// released local file or inline base64) with the standard library's MIME packages: From is the connection's
// mailbox, Date and Message-ID are generated, every header value is free of control characters, and no
// header, flag, or raw message comes from an argument. It is stored with one APPEND and the flag \Draft in
// the one folder the server marks with the SPECIAL-USE attribute \Drafts, which is never guessed by name and
// must be inside the folder targets. drafts.update stores the new draft first and then removes the old UID
// with UID EXPUNGE (UIDPLUS is checked before anything is written); drafts.update and drafts.delete touch
// only a message that carries \Draft. Nothing is sent, and an outcome that is unknown is never repeated.
//
// A message is sent over SMTP with the same name and password as for IMAP. From and the envelope sender are
// the connection's mailbox, which must be inside the sender targets when there are any; recipients are the
// typed To, Cc, and Bcc only, and Bcc appears in no header. A reply carries In-Reply-To and References as
// validated Message-IDs. The submission has exactly one DATA transfer and is never repeated: a failure before
// its end means nothing was sent, a refusal by reply code after it means the server declined the message, and
// any other failure after it is reported as maybe sent. The Sent folder (the one SPECIAL-USE \Sent folder
// inside the folder targets) is identified before anything is sent; afterwards the sent message, without a
// Bcc header, is stored there with \Seen, and a failed copy is reported without undoing the send. drafts.send
// reads the draft with BODY.PEEK, accepts only the structure the draft tools write, rewrites its headers from
// checked values, drops Bcc, and leaves the draft in place.
//
// SEARCH uses fixed, typed criteria only (a since and before date, unread, and one validated sender address).
// No free search string and no raw IMAP command ever comes from an argument. The UID window and the number
// of results are capped.
//
// Everything a mailbox answers with is untrusted data from third parties. Every string is cleaned of control
// characters and capped, and the data carries its own sensitivity class. IMAP response texts never reach an
// error message.
package imapsmtp

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/ratelimit"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// RolePassword is the single secret role a provider of this package declares: the password of the mailbox.
const RolePassword = "password"

const (
	defaultTimeout = 30 * time.Second
	// transferTimeout replaces defaultTimeout for an attachment written to a local file.
	transferTimeout = 30 * time.Minute
	maxPassword     = 1024
)

// Encryption is how a connection to a mail server gets its TLS.
type Encryption int

const (
	// ImplicitTLS starts the connection with TLS.
	ImplicitTLS Encryption = iota
	// StartTLS switches a plain connection to TLS before any login; a server that refuses is abandoned.
	StartTLS
)

// Server is one mail server.
type Server struct {
	Host       string
	Port       int
	Encryption Encryption
}

// Addr returns host and port in the form a dialer takes.
func (s Server) Addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// Service describes one mail service; its Invoke methods are the handlers of the mail tools.
type Service struct {
	// Name is the service in every message a person reads.
	Name string
	IMAP Server
	SMTP Server
	// Login is the login name on both servers; empty means the mailbox address of the connection.
	Login string
	// LoginRole, when set, is the role of the credential that holds the login name, read for every call.
	LoginRole string
	// NamedFolders admits the targets trash/PATH, drafts/PATH, and sent/PATH, which name the folder of a task.
	NamedFolders bool
	// Limiters holds the request budget of every mailbox login.
	Limiters *ratelimit.Registry

	// DialIMAP and DialSMTP replace the dialers in tests; a guard test keeps them unset everywhere else.
	DialIMAP func(ctx context.Context, trust provider.Trust) (net.Conn, error)
	DialSMTP func(ctx context.Context, trust provider.Trust) (net.Conn, *tls.Config, error)
}

// withArticle returns the name with its indefinite article.
func (s *Service) withArticle() string { return withArticle(s.Name) }

func withArticle(name string) string {
	if name != "" && strings.ContainsRune("AEIOUaeiou", rune(name[0])) {
		return "an " + name
	}
	return "a " + name
}

func (s *Service) login(mailbox string) string {
	if s.Login != "" {
		return s.Login
	}
	return mailbox
}

func (s Server) tlsConfig(ctx context.Context, trust provider.Trust) *tls.Config {
	return provider.TLSConfig(ctx, trust, s.Host, s.Addr())
}

// dial opens the transport connection: with ImplicitTLS a verified *tls.Conn, with StartTLS a plain one the
// caller has to switch.
func (s Server) dial(ctx context.Context, trust provider.Trust) (net.Conn, error) {
	plain := &net.Dialer{Timeout: defaultTimeout}
	if s.Encryption == StartTLS {
		return plain.DialContext(ctx, "tcp", s.Addr())
	}
	return (&tls.Dialer{NetDialer: plain, Config: s.tlsConfig(ctx, trust)}).DialContext(ctx, "tcp", s.Addr())
}

func (s *Service) dialIMAP(ctx context.Context, trust provider.Trust) (net.Conn, error) {
	if s.DialIMAP != nil {
		return s.DialIMAP(ctx, trust)
	}
	conn, err := s.IMAP.dial(ctx, trust)
	if err != nil {
		return nil, err
	}
	return provider.BudgetConn(ctx, conn), nil
}

// imapClient starts the IMAP session on conn, for StartTLS after the switch to TLS.
func (c *Client) imapClient(ctx context.Context, op string, conn net.Conn) (*imapclient.Client, error) {
	server := c.service.IMAP
	if server.Encryption != StartTLS {
		return imapclient.New(conn, &imapclient.Options{}), nil
	}
	client, err := imapclient.NewStartTLS(conn, &imapclient.Options{TLSConfig: server.tlsConfig(ctx, c.trust)})
	if err == nil {
		return client, nil
	}
	var refused *imap.Error
	if errors.As(err, &refused) && refused.Type != imap.StatusResponseTypeBye {
		c.fault = FaultEncryption
		return nil, &provider.Error{Class: provider.ClassProviderError, Op: op, Original: imapOriginal(refused),
			Message: c.service.Name + " did not offer STARTTLS, so no credential was sent"}
	}
	return nil, c.service.loginFailure(op, provider.TLSError(ctx, c.trust, err))
}

// Client binds one mailbox login to the folder and sender scope of its connection.
type Client struct {
	service  *Service
	scope    scope
	login    string // from Service.LoginRole; empty otherwise
	fault    Fault  // of the last probe, where the error class cannot say it
	password string
	trust    provider.Trust
	limiter  *ratelimit.Limiter
}

// Open resolves the mailbox password of one selected connection and returns a client for its scope.
func (s *Service) Open(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor) (*Client, error) {
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	return s.newClient(ctx, bound, resolved, secrets, red)
}

// newClient resolves the mailbox password of resolved for the login of bound.mailbox.
func (s *Service) newClient(ctx context.Context, bound scope, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor) (*Client, error) {
	const op = "open"
	if secrets == nil {
		return nil, provider.Fail(op, "no credential resolver was configured")
	}
	login, err := s.resolveLogin(ctx, resolved, secrets)
	if err != nil {
		return nil, err
	}
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, RolePassword)
	if err != nil {
		return nil, err
	}
	if !validPassword(value.Secret) {
		return nil, &provider.Error{Class: provider.ClassAuth, Op: op, Message: "the mailbox password is unusable"}
	}
	if red != nil {
		red.Add(value.Secret)
	}
	client := &Client{service: s, scope: bound, login: login, password: value.Secret, trust: provider.TrustOf(value)}
	client.limiter = s.Limiters.For(client.loginName() + "\x00" + value.Secret)
	return client, nil
}

// validPassword keeps an obviously unusable value out of the LOGIN command. The real check is the server's.
func validPassword(value string) bool {
	if value == "" || len(value) > maxPassword || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// boundScope reads the connection's scope, wrapping a parse failure as a provider error; both a missing
// connection and a malformed target are configuration problems that exist before any secret is resolved.
func (s *Service) boundScope(resolved *config.Resolved) (scope, error) {
	if resolved == nil {
		return scope{}, provider.Fail("open", "no connection was selected")
	}
	bound, err := s.scopeOf(resolved)
	if err != nil {
		return scope{}, provider.Fail("open", err.Error())
	}
	return bound, nil
}

// session is one logged-in IMAP connection. close ends it and must always be called.
type session struct {
	service *Service
	client  *imapclient.Client
	conn    net.Conn
	close   func()
	scope   scope

	delimKnown bool
	delim      string // hierarchy delimiter of the server; empty for a flat hierarchy
}

// folderOK is the final folder check of one operation, run after login and before any SELECT, EXAMINE, or
// MOVE on that folder. A folder that is a folder/PATH target itself (or any folder without folder targets)
// and begins with no exclusion's name is decided without a question. Any other name may be a subfolder of a
// target or an exclusion: the server's hierarchy delimiter decides, asked once per session (LIST "" "")
// unless a LIST answer already provided it. A failed question refuses without naming a folder.
func (s *session) folderOK(op, name string) error {
	if s.scope.excludesFolder(name, "") {
		return invalidRequest("folder is outside the targets of this connection")
	}
	if s.scope.allowsExact(name) && !s.scope.mayBeExcluded(name) {
		return nil
	}
	if !s.delimKnown {
		listed, err := s.client.List("", "", nil).Collect()
		if err != nil {
			return s.service.failure(op, err)
		}
		s.delimKnown = true
		for _, data := range listed {
			if data.Delim != 0 {
				s.delim = string(data.Delim)
			}
		}
	}
	if !s.scope.allowsFolderDelim(name, s.delim) {
		return invalidRequest("folder is outside the targets of this connection")
	}
	return nil
}

// abort drops the transport at once. It ends a transfer that stopped reading a literal, which a regular
// logout could not get past.
func (s *session) abort() { _ = s.conn.Close() }

// connect opens the connection and logs in. One operation uses one connection, closed when it ends.
func (c *Client) connect(ctx context.Context, op string) (*session, error) {
	return c.connectWithin(ctx, op, defaultTimeout)
}

// connectWithin is connect with the time the whole operation may take, which a large attachment transfer
// raises above the default.
func (c *Client) connectWithin(ctx context.Context, op string, timeout time.Duration) (*session, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, provider.Waited(op, c.service.Name, err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	conn, err := c.service.dialIMAP(ctx, c.trust)
	if err != nil {
		cancel()
		c.dialFault(err)
		return nil, provider.Transport(op, c.service.Name, provider.TLSError(ctx, c.trust, err))
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	client, err := c.imapClient(ctx, op, conn)
	if err != nil {
		stop()
		_ = conn.Close()
		cancel()
		return nil, err
	}
	closer := func() {
		stop()
		_ = client.Logout().Wait()
		_ = client.Close()
		cancel()
	}
	if err := client.Login(c.loginName(), c.password).Wait(); err != nil {
		closer()
		return nil, c.service.loginFailure(op, err)
	}
	return &session{service: c.service, client: client, conn: conn, close: closer, scope: c.scope}, nil
}

// loginFailure normalises a failed LOGIN. A tagged NO or BAD from the server is a rejected login whatever
// its text says; anything else is a transport failure. The message never carries the server's text; the
// answer travels separately in Original.
func (s *Service) loginFailure(op string, err error) error {
	var imapErr *imap.Error
	if errors.As(err, &imapErr) {
		if imapErr.Type == imap.StatusResponseTypeBye {
			return &provider.Error{Class: provider.ClassUnreachable, Op: op, Message: s.Name + " closed the connection",
				Original: imapOriginal(imapErr)}
		}
		return &provider.Error{Class: provider.ClassAuth, Op: op,
			Message: s.rejectedLogin(), Original: imapOriginal(imapErr)}
	}
	return provider.Transport(op, s.Name, err)
}

// imapOriginal keeps the server's tagged answer (type, response code, text) apart from Qatlas' message.
func imapOriginal(e *imap.Error) *provider.Original {
	return &provider.Original{Entries: []provider.OriginalEntry{{
		Type: string(e.Type), Code: string(e.Code), Message: e.Text}}}
}

// failure normalises a failure after login to a stable class. The message never carries the server's text;
// the answer travels separately in Original.
func (s *Service) failure(op string, err error) error {
	var imapErr *imap.Error
	if !errors.As(err, &imapErr) {
		return provider.Transport(op, s.Name, err)
	}
	e := &provider.Error{Class: provider.ClassProviderError, Op: op, Message: s.Name + " rejected the operation",
		Original: imapOriginal(imapErr)}
	switch {
	case imapErr.Type == imap.StatusResponseTypeBye:
		e.Class, e.Message = provider.ClassUnreachable, s.Name+" closed the connection"
	case imapErr.Code == imap.ResponseCodeNonExistent:
		e.Class, e.Message = provider.ClassNotFound, s.Name+" does not hold this folder or does not show it to this mailbox"
	case imapErr.Code == imap.ResponseCodeNoPerm, imapErr.Code == imap.ResponseCodeAuthorizationFailed:
		e.Class, e.Message = provider.ClassPermission, "this mailbox may not perform this operation"
	case imapErr.Code == imap.ResponseCodeAuthenticationFailed, imapErr.Code == imap.ResponseCodeExpired:
		e.Class, e.Message = provider.ClassAuth, s.rejectedLogin()
	case imapErr.Code == imap.ResponseCodeUnavailable:
		e.Class, e.Message = provider.ClassUnreachable, s.Name+" is unavailable"
	}
	return e
}

// invalidRequest refuses a request the connection's own configuration decides against. No message ever
// quotes the refused value or names what the connection does allow.
func invalidRequest(message string) error {
	return &provider.InvalidRequestError{Message: message}
}

// clean makes one string from the mailbox safe to return: valid UTF-8, no control or line-separator
// character, and at most max runes.
func clean(value string, max int) string {
	value = strings.ToValidUTF8(value, "�")
	var builder strings.Builder
	count := 0
	for _, r := range value {
		if count >= max {
			break
		}
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			r = ' '
		}
		builder.WriteRune(r)
		count++
	}
	return builder.String()
}

// TestConnection logs in and lists the INBOX name, the smallest read that proves the address, the password,
// and the LIST command.
func (s *Service) TestConnection(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor) (provider.Class, error) {
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		var providerErr *provider.Error
		if errors.As(err, &providerErr) {
			return providerErr.Class, nil
		}
		return "", err
	}
	const op = "test connection"
	conn, err := client.connect(ctx, op)
	if err == nil {
		defer conn.close()
		_, err = conn.client.List("", "INBOX", nil).Collect()
		if err != nil {
			err = s.failure(op, err)
		}
	}
	if err != nil {
		var providerErr *provider.Error
		if errors.As(err, &providerErr) {
			return providerErr.Class, nil
		}
		return provider.ClassProviderError, nil
	}
	return provider.ClassOK, nil
}
