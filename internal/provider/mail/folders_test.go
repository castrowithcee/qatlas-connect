package mail

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/mailtest"
)

func assertNoFolderChange(t *testing.T, e *environment) {
	t.Helper()
	for _, line := range strings.Split(e.s.IMAPWire.String(), "\r\n") {
		for _, command := range []string{" CREATE ", " RENAME ", " DELETE ", " UID COPY "} {
			if strings.Contains(line, command) && !strings.HasPrefix(line, "*") && !strings.Contains(line, "CAPABILITY") {
				t.Errorf("a change was sent: %q", line)
			}
		}
	}
}

func TestFolderChangesAndCopy(t *testing.T) {
	e := newEnvironment(t, mailtest.Behaviour{}, map[string][]string{"c": nil})
	ref := e.add(t, "INBOX")
	for _, step := range []struct{ tool, arguments, want string }{
		{"folders.create", `{"folder":"Work"}`, `"folder":"Work"`},
		{"messages.copy", with(ref, `"destination":"Work"`), `"destination":"Work"`},
		{"folders.rename", `{"folder":"Work","new_name":"Done"}`, `"new_name":"Done"`},
		{"folders.list", `{}`, `"messages":1,"name":"Done"`},
		{"folders.delete", `{"folder":"Done","messages":1}`, `"messages":1`},
	} {
		result, err := e.invoke(step.tool, "c", step.arguments)
		if err != nil || !strings.Contains(result, step.want) {
			t.Fatalf("%s = %s, %v", step.tool, result, err)
		}
	}
}

func TestFolderChangesStayInsideTargets(t *testing.T) {
	targets := []string{"folder/INBOX", "folder/Work", "folder/Team/*", "folder/Deep/Er/*"}
	cases := []struct{ name, tool, arguments string }{
		{"create outside", "folders.create", `{"folder":"Other"}`},
		{"create excluded", "folders.create", `{"folder":"Work/Secret"}`},
		{"create a parent outside", "folders.create", `{"folder":"Deep/Er/New"}`},
		{"create the tree itself", "folders.create", `{"folder":"Team"}`},
		{"rename outside", "folders.rename", `{"folder":"Work/A","new_name":"Other"}`},
		{"rename from outside", "folders.rename", `{"folder":"Other","new_name":"Work/B"}`},
		{"rename into an exclusion", "folders.rename", `{"folder":"Work/A","new_name":"Work/Secret"}`},
		{"rename moves a child into an exclusion", "folders.rename", `{"folder":"Work/A","new_name":"Work/B"}`},
		{"rename above an exclusion", "folders.rename", `{"folder":"Work","new_name":"Team/Work"}`},
		{"delete above an exclusion", "folders.delete", `{"folder":"Work","messages":0}`},
		{"delete outside", "folders.delete", `{"folder":"Other","messages":0}`},
		{"copy outside", "messages.copy", `{"folder":"INBOX","uid":1,"uidvalidity":1,"destination":"Other"}`},
		{"copy excluded", "messages.copy", `{"folder":"INBOX","uid":1,"uidvalidity":1,"destination":"Work/Secret"}`},
		{"copy from outside", "messages.copy", `{"folder":"Other","uid":1,"uidvalidity":1,"destination":"Work"}`},
		{"wildcard", "folders.create", `{"folder":"Work/*"}`},
		{"control character", "folders.create", `{"folder":"Work/a\r\nb"}`},
		{"empty level", "folders.create", `{"folder":"Work//x"}`},
		{"trailing delimiter", "folders.create", `{"folder":"Work/x/"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnvironment(t, mailtest.Behaviour{}, map[string][]string{"c": targets})
			connection := e.cfg.Connections["c"]
			connection.Exclude = []string{"folder/Work/Secret", "folder/Work/B/C"}
			e.cfg.Connections["c"] = connection
			for _, name := range []string{"Work", "Work/A", "Work/A/C", "Work/Secret", "Other"} {
				e.s.Folder(t, name)
			}
			_, err := e.invoke(c.tool, "c", c.arguments)
			if err == nil || strings.Contains(err.Error(), "Secret") || strings.Contains(err.Error(), "Other") {
				t.Fatalf("err = %v", err)
			}
			assertNoFolderChange(t, e)
		})
	}
}

func TestProtectedFoldersAndSubfolders(t *testing.T) {
	e := newEnvironment(t, mailtest.Behaviour{}, map[string][]string{"c": {"trash/Keep/Bin", "sent/Out", "drafts/Gone/Draft"}})
	for name, use := range map[string]imap.MailboxAttr{"Trash": imap.MailboxAttrTrash, "Drafts": imap.MailboxAttrDrafts,
		"Box/Sent": imap.MailboxAttrSent} {
		e.s.Folder(t, name, use)
	}
	for _, name := range []string{"Box", "Keep", "Keep/Bin", "Out", "Gone", "Tree", "Tree/Leaf"} {
		e.s.Folder(t, name)
	}
	for _, name := range []string{"inbox", "Trash", "Drafts", "Box/Sent", "Box", "Keep", "Keep/Bin", "Out", "Gone"} {
		for tool, extra := range map[string]string{"folders.delete": `"messages":0`, "folders.rename": `"new_name":"New"`} {
			_, err := e.invoke(tool, "c", `{"folder":"`+name+`",`+extra+`}`)
			if err == nil || !strings.Contains(err.Error(), "cannot be renamed or deleted") {
				t.Errorf("%s %s: err = %v", tool, name, err)
			}
		}
	}
	if _, err := e.invoke("folders.delete", "c", `{"folder":"Tree","messages":0}`); err == nil ||
		!strings.Contains(err.Error(), "folders below it") {
		t.Errorf("delete with subfolders: %v", err)
	}
	assertNoFolderChange(t, e)
}

func TestFolderDeleteNeedsConfirmationAndTheNumber(t *testing.T) {
	e := newEnvironment(t, mailtest.Behaviour{}, map[string][]string{"c": nil, "s": {"sender/other@example.test"}})
	e.s.Folder(t, "Old")
	e.add(t, "Old")
	_, err := e.core.Invoke(t.Context(), application.InvokeRequest{Operation: Provider + ".folders.delete",
		Connection: "c", Arguments: json.RawMessage(`{"folder":"Old","messages":1}`)})
	var confirm *application.ConfirmationRequiredError
	if !errors.As(err, &confirm) || !strings.Contains(confirm.Summary, `1 messages in it: "Old"`) {
		t.Fatalf("err = %#v", err)
	}
	if n := e.s.Accepted.Load(); n != 0 || e.reads != 0 {
		t.Errorf("unconfirmed: %d connections, %d secret reads", n, e.reads)
	}
	for connection, want := range map[string]string{"c": "holds 1 messages", "s": "only an empty folder"} {
		given := map[string]string{"c": "0", "s": "1"}[connection]
		_, err := e.invoke("folders.delete", connection, `{"folder":"Old","messages":`+given+`}`)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", connection, err, want)
		}
	}
	assertNoFolderChange(t, e)
}

// A server without LIST-STATUS is asked with STATUS; one with it is not.
func TestFolderCounts(t *testing.T) {
	for name, listStatus := range map[string]bool{"status": false, "list-status": true} {
		caps := imap.CapSet{imap.CapIMAP4rev1: {}}
		if listStatus {
			caps[imap.CapListStatus], caps[imap.CapListExtended] = struct{}{}, struct{}{}
		}
		e := newEnvironment(t, mailtest.Behaviour{Caps: caps}, map[string][]string{"c": nil})
		e.add(t, "INBOX")
		result, err := e.invoke("folders.list", "c", `{}`)
		if err != nil || !strings.Contains(result, `"messages":1`) {
			t.Fatalf("%s: %s, %v", name, result, err)
		}
		asked := slices.ContainsFunc(strings.Split(e.s.IMAPWire.String(), "\r\n"), func(line string) bool {
			return !strings.HasPrefix(line, "*") && strings.Contains(line, " STATUS INBOX")
		})
		if asked == listStatus {
			t.Errorf("%s: separate STATUS = %t", name, asked)
		}
	}
}

// faulty answers every change with a refusal, or applies nothing and drops the connection.
type faulty struct {
	imapserver.SessionIMAP4rev2
	conn *imapserver.Conn
	drop bool
}

func (f faulty) fail() error {
	if f.drop {
		_ = f.conn.NetConn().Close()
	}
	return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "not supported"}
}

func (f faulty) Create(string, *imap.CreateOptions) error         { return f.fail() }
func (f faulty) Rename(string, string, *imap.RenameOptions) error { return f.fail() }
func (f faulty) Delete(string) error                              { return f.fail() }
func (f faulty) Copy(imap.NumSet, string) (*imap.CopyData, error) { return nil, f.fail() }

func TestRefusedAndUnclearChanges(t *testing.T) {
	for name, drop := range map[string]bool{"refused": false, "unclear": true} {
		for _, tool := range []string{"folders.create", "folders.rename", "folders.delete", "messages.copy"} {
			t.Run(name+" "+tool, func(t *testing.T) {
				e := newEnvironment(t, mailtest.Behaviour{Wrap: func(s imapserver.Session, c *imapserver.Conn) imapserver.Session {
					return faulty{s.(imapserver.SessionIMAP4rev2), c, drop}
				}}, map[string][]string{"c": nil})
				e.s.Folder(t, "Old")
				arguments := map[string]string{"folders.create": `{"folder":"New"}`,
					"folders.rename": `{"folder":"Old","new_name":"New"}`,
					"folders.delete": `{"folder":"Old","messages":0}`,
					"messages.copy":  with(e.add(t, "INBOX"), `"destination":"Old"`)}[tool]
				_, err := e.invoke(tool, "c", arguments)
				if err == nil || strings.Contains(err.Error(), "may have been") != drop {
					t.Fatalf("err = %v", err)
				}
				verb := map[string]string{"folders.create": " CREATE ", "folders.rename": " RENAME ",
					"folders.delete": " DELETE ", "messages.copy": " UID COPY "}[tool]
				if n := strings.Count(e.s.IMAPWire.String(), verb); n != 1 {
					t.Errorf("%d requests, want exactly one", n)
				}
			})
		}
	}
}
