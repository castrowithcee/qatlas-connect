package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/mailtest"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	mailbox     = "box@example.test"
	userEnv     = "TEST_MAIL_USERNAME"
	passwordEnv = "TEST_MAIL_PASSWORD"
)

type environment struct {
	core    *application.Core
	red     *redact.Redactor
	s       *mailtest.Servers
	secrets *secret.Resolver
	reads   int
	cfg     *config.Config
}

// newEnvironment has one connection per name in targets, each with the mailbox target and every tool.
func newEnvironment(t *testing.T, b mailtest.Behaviour, connections map[string][]string) *environment {
	t.Helper()
	s := mailtest.New(t, b)
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatalf("Register() = %v", err)
	}
	var all []string
	for _, descriptor := range reg.Provider(Provider) {
		all = append(all, descriptor.ID)
	}
	login := b.LoginName
	if login == "" {
		login = "login-name"
	}
	e := &environment{s: s, red: &redact.Redactor{}}
	e.secrets = secret.NewWith(func(name string) string {
		e.reads++
		switch name {
		case userEnv:
			return login
		case passwordEnv:
			return s.Password
		}
		return ""
	}, nil, nil, e.red)
	e.cfg = config.New(reg)
	e.cfg.Services["post"] = config.Service{Provider: Provider, Addresses: s.Addresses(b.StartTLS), CACertificates: s.PEM}
	e.cfg.Credentials["account"] = config.Credential{Type: config.CredentialTypeEnv,
		Values: map[string]string{roleUsername: userEnv, "password": passwordEnv}}
	files := config.Files{Read: []string{t.TempDir()}}
	for name, targets := range connections {
		e.cfg.Connections[name] = config.Connection{Service: "post", Credential: "account", Effects: config.Effects(),
			Tools: all, Files: files, Targets: append([]string{"mailbox/" + mailbox}, targets...)}
	}
	e.core = application.New(reg, e.cfg, e.secrets, e.red)
	return e
}

func (e *environment) invoke(tool, connection, arguments string) (string, error) {
	response, err := e.core.Invoke(context.Background(), application.InvokeRequest{
		Operation: Provider + "." + tool, Connection: connection, Arguments: json.RawMessage(arguments), Confirmed: true,
	})
	return string(response.Result), err
}

func (e *environment) add(t *testing.T, folder string, flags ...imap.Flag) string {
	t.Helper()
	raw := "From: " + mailbox + "\r\nTo: a@example.test\r\nSubject: s\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\nbody\r\n"
	data, err := e.s.User.Append(folder, literal{strings.NewReader(raw)}, &imap.AppendOptions{Flags: flags})
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`{"folder":%q,"uid":%d,"uidvalidity":%d}`, folder, data.UID, data.UIDValidity)
}

type literal struct{ *strings.Reader }

func (l literal) Size() int64 { return int64(l.Len()) }

func with(ref, extra string) string { return strings.TrimSuffix(ref, "}") + "," + extra + "}" }

const sendArguments = `{"to":["a@example.test"],"subject":"s","body":"b"}`

// Both ways to TLS carry every step: the login name is the user name, the sender the mailbox of the target.
func TestSendsAndReadsOverBothEncryptions(t *testing.T) {
	for name, startTLS := range map[string]bool{"tls": false, "starttls": true} {
		t.Run(name, func(t *testing.T) {
			e := newEnvironment(t, mailtest.Behaviour{StartTLS: startTLS}, map[string][]string{"c": nil})
			e.s.Folder(t, "Sent", imap.MailboxAttrSent)
			listed, err := e.invoke("folders.list", "c", `{}`)
			if err != nil || !strings.Contains(listed, "INBOX") {
				t.Fatalf("folders.list = %s, %v", listed, err)
			}
			sent, err := e.invoke("messages.send", "c", sendArguments)
			if err != nil || !strings.Contains(sent, `"copy_stored":true`) {
				t.Fatalf("messages.send = %s, %v", sent, err)
			}
			wire := e.s.SMTPWire.String()
			if !strings.Contains(wire, "MAIL FROM:<"+mailbox+">") || !strings.Contains(wire, "From: "+mailbox) {
				t.Errorf("sender is not the mailbox target: %q", wire)
			}
			if strings.Contains(e.s.Raw.String(), e.s.Password) {
				t.Error("the password left in plain text")
			}
			if got := e.red.Apply(mailbox + " login-name"); got != mailbox+" login-name" {
				t.Errorf("the address or user name is redacted: %q", got)
			}
		})
	}
}

func TestMetadata(t *testing.T) {
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatal(err)
	}
	m, _ := reg.ProviderMetadata(Provider)
	if m.Name != "Mail (other provider)" || m.NameDE != "Mail (anderer Anbieter)" || !m.NoBaseURL ||
		len(m.FormerIDs) != 0 || len(m.Addresses) != 2 || len(m.SecretRoles) != 2 || !m.SecretRoles[0].Identifier ||
		m.SecretRoles[1].Identifier || len(m.Tools) != 17 || len(m.Profiles) != 3 || len(m.Target.Kinds) != 6 {
		t.Fatalf("metadata = %+v", m)
	}
	assertProfiles(t, m.Profiles)
	for _, d := range reg.Provider(Provider) {
		if d.Risk.Effect != capability.EffectRead {
			assertNoServerArguments(t, d)
		}
	}
}

func assertProfiles(t *testing.T, profiles []config.ToolProfile) {
	t.Helper()
	for _, p := range profiles {
		for _, never := range []string{"messages.expunge", "drafts.delete", "messages.send", "drafts.send", "folders.delete"} {
			if slices.Contains(p.Tools, Provider+"."+never) {
				t.Errorf("profile %s selects %s", p.ID, never)
			}
		}
	}
}

func assertNoServerArguments(t *testing.T, d capability.Descriptor) {
	t.Helper()
	var schema struct {
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(d.InputSchema, &schema); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"host", "server", "port", "from", "sender", "headers", "header"} {
		if _, ok := schema.Properties[forbidden]; ok {
			t.Errorf("%s takes %s", d.ID, forbidden)
		}
	}
}

func TestSendRefusesServerAndSenderArguments(t *testing.T) {
	e := newEnvironment(t, mailtest.Behaviour{}, map[string][]string{"c": nil})
	for _, extra := range []string{`"from":"a@example.test"`, `"host":"h.example.test"`, `"port":25`,
		`"headers":{"X":"y"}`} {
		if _, err := e.invoke("messages.send", "c", with(sendArguments, extra)); err == nil {
			t.Errorf("accepted %s", extra)
		}
	}
	if n := e.s.Accepted.Load(); n != 0 {
		t.Errorf("%d connections for refused arguments", n)
	}
}

// A server without MOVE, UIDPLUS, or SPECIAL-USE changes nothing and the message says why.
func TestMissingCapabilitiesChangeNothing(t *testing.T) {
	cases := []struct{ tool, missing, message string }{
		{"messages.move", "MOVE", "does not offer MOVE"},
		{"messages.delete", "MOVE", "does not offer MOVE"},
		{"messages.expunge", "UIDPLUS", "UIDPLUS"},
		{"drafts.delete", "UIDPLUS", "UIDPLUS"},
		{"messages.delete", "SPECIAL-USE", "does not offer SPECIAL-USE and the connection names no trash folder"},
		{"drafts.create", "SPECIAL-USE", "names no drafts folder"},
		{"messages.send", "SPECIAL-USE", "names no sent folder"},
	}
	for _, c := range cases {
		t.Run(c.tool+" without "+c.missing, func(t *testing.T) {
			caps := imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapMove: {}, imap.CapUIDPlus: {}, imap.CapSpecialUse: {}}
			delete(caps, imap.Cap(c.missing))
			e := newEnvironment(t, mailtest.Behaviour{Caps: caps}, map[string][]string{"c": nil})
			e.s.Folder(t, "Trash", imap.MailboxAttrTrash)
			e.s.Folder(t, "Drafts", imap.MailboxAttrDrafts)
			e.s.Folder(t, "Sent", imap.MailboxAttrSent)
			arguments := e.add(t, "INBOX")
			switch c.tool {
			case "messages.move":
				arguments = with(arguments, `"destination":"Trash"`)
			case "drafts.delete":
				arguments = e.add(t, "Drafts", imap.FlagDraft)
			case "drafts.create", "messages.send":
				arguments = sendArguments
			}
			_, err := e.invoke(c.tool, "c", arguments)
			if err == nil || !strings.Contains(err.Error(), c.message) {
				t.Fatalf("err = %v, want %q", err, c.message)
			}
			assertUnchanged(t, e)
		})
	}
}

func assertUnchanged(t *testing.T, e *environment) {
	t.Helper()
	wire := e.s.IMAPWire.String()
	for _, command := range []string{" UID MOVE ", " UID STORE ", " APPEND ", "EXPUNGE ", " UID COPY "} {
		for _, line := range strings.Split(wire, "\r\n") {
			if strings.Contains(line, command) && !strings.HasPrefix(line, "*") && !strings.Contains(line, "CAPABILITY") {
				t.Errorf("a change was sent: %q", line)
			}
		}
	}
	if strings.Contains(e.s.SMTPWire.String(), "MAIL FROM") {
		t.Error("a message was submitted")
	}
}

func TestNamedFolders(t *testing.T) {
	cases := []struct {
		name    string
		targets []string
		exclude []string
		ok      bool
	}{
		{"inside", []string{"folder/INBOX", "folder/Bin", "trash/Bin"}, nil, true},
		{"without folder targets", []string{"trash/Bin"}, nil, true},
		{"outside", []string{"folder/INBOX", "trash/Bin"}, nil, false},
		{"excluded", []string{"trash/Bin"}, []string{"folder/Bin"}, false},
		{"missing", []string{"trash/Nothing"}, nil, false},
		{"below an excluded folder", []string{"trash/Old/Bin"}, []string{"folder/Old/*"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// No SPECIAL-USE, so only the name can find the folder.
			e := newEnvironment(t, mailtest.Behaviour{Caps: imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapMove: {}}},
				map[string][]string{"c": c.targets})
			connection := e.cfg.Connections["c"]
			connection.Exclude = c.exclude
			e.cfg.Connections["c"] = connection
			e.s.Folder(t, "Bin")
			e.s.Folder(t, "Old")
			e.s.Folder(t, "Old/Bin")
			result, err := e.invoke("messages.delete", "c", e.add(t, "INBOX"))
			if c.ok {
				if err != nil || !strings.Contains(result, `"destination":"Bin"`) {
					t.Fatalf("messages.delete = %s, %v", result, err)
				}
				if !strings.Contains(e.s.IMAPWire.String(), " UID MOVE ") {
					t.Error("the wire does not show the move, so assertUnchanged would not either")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "nothing was changed") || strings.Contains(err.Error(), "Bin") {
				t.Fatalf("err = %v", err)
			}
			assertUnchanged(t, e)
		})
	}
}

// A named folder wins over the folder the server marks, for every task.
func TestNamedFolderGoesBeforeTheMark(t *testing.T) {
	e := newEnvironment(t, mailtest.Behaviour{}, map[string][]string{"c": {"drafts/Mine", "sent/Out", "trash/Bin"}})
	for name, use := range map[string]imap.MailboxAttr{"Trash": imap.MailboxAttrTrash, "Drafts": imap.MailboxAttrDrafts,
		"Sent": imap.MailboxAttrSent} {
		e.s.Folder(t, name, use)
	}
	for _, name := range []string{"Mine", "Out", "Bin"} {
		e.s.Folder(t, name)
	}
	for _, step := range []struct{ tool, arguments, want string }{
		{"drafts.create", sendArguments, `"folder":"Mine"`},
		{"messages.send", sendArguments, `"sent_folder":"Out"`},
		{"messages.delete", e.add(t, "INBOX"), `"destination":"Bin"`},
		{"drafts.delete", e.add(t, "Mine", imap.FlagDraft), `"folder":"Mine"`},
		{"drafts.send", e.add(t, "Mine", imap.FlagDraft), `"sent_folder":"Out"`},
	} {
		result, err := e.invoke(step.tool, "c", step.arguments)
		if err != nil || !strings.Contains(result, step.want) {
			t.Fatalf("%s = %s, %v", step.tool, result, err)
		}
	}
}

func TestNamedFolderTargetsAreBounded(t *testing.T) {
	for name, values := range map[string][]string{
		"twice":    {"trash/A", "trash/B"},
		"wildcard": {"sent/A*"},
		"empty":    {"drafts/"},
	} {
		if err := base.ValidateTargets(append([]string{"mailbox/" + mailbox}, values...), nil); err == nil {
			t.Errorf("%s: accepted %q", name, values)
		}
	}
	if err := base.ValidateTargets([]string{"mailbox/" + mailbox}, []string{"trash/A"}); err == nil {
		t.Error("accepted a named folder as an exclusion")
	}
}

// The target picker reads the folders of the mailbox with the user name of the credential.
func TestTargetBrowserListsFolders(t *testing.T) {
	e := newEnvironment(t, mailtest.Behaviour{}, map[string][]string{"c": nil})
	resolved, err := e.cfg.Resolve("c", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := secret.ForConnection(context.Background(), resolved)
	page, err := listTargets(ctx, resolved, e.secrets, e.red,
		config.TargetListRequest{Kind: "folder", Parent: "mailbox/" + mailbox})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].Target != "folder/INBOX" {
		t.Fatalf("listTargets() = %+v, %v", page, err)
	}
}

func TestAddressesAreCheckedBeforeSecretsAndIO(t *testing.T) {
	good := []config.ServiceAddress{{Purpose: purposeReceive, URL: "imaps://imap.example.invalid:993"},
		{Purpose: purposeSend, URL: "smtps://smtp.example.invalid:465"}}
	for name, addresses := range map[string][]config.ServiceAddress{
		"missing": good[:1],
		"https":   {{Purpose: purposeReceive, URL: "https://secret-host.example.invalid"}, good[1]},
		"swapped": {{Purpose: purposeReceive, URL: good[1].URL}, {Purpose: purposeSend, URL: good[0].URL}},
	} {
		reads := 0
		secrets := secret.NewWith(func(string) string { reads++; return "x" }, nil, nil, &redact.Redactor{})
		resolved := &config.Resolved{Addresses: addresses, Targets: []string{"mailbox/" + mailbox}}
		class, testErr := TestConnection(context.Background(), resolved, secrets, nil)
		_, err := serviceFor(resolved)
		if class == provider.ClassOK || testErr != nil || err == nil || reads != 0 ||
			strings.Contains(err.Error(), "example.invalid") {
			t.Errorf("%s: class = %q, %v, err = %v, reads = %d", name, class, testErr, err, reads)
		}
	}
}

func TestAnUnusableUserNameEndsBeforeAnyConnection(t *testing.T) {
	for _, name := range []string{strings.Repeat("a", 257), "a\r\nb"} {
		e := newEnvironment(t, mailtest.Behaviour{LoginName: name}, map[string][]string{"c": nil})
		_, err := e.invoke("folders.list", "c", `{}`)
		var providerErr *provider.Error
		if !errors.As(err, &providerErr) || providerErr.Class != provider.ClassAuth || e.s.Accepted.Load() != 0 {
			t.Errorf("err = %v, connections = %d", err, e.s.Accepted.Load())
		}
	}
}
