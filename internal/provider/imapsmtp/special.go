package imapsmtp

import (
	"slices"

	"github.com/emersion/go-imap/v2"
)

// trashFolder finds the trash folder: the one the connection names, else the one folder the server marks
// \Trash. A mailbox with none or several, a server without SPECIAL-USE, and a trash folder outside the
// connection's folder targets are all refused; a name is never guessed.
func (c *Client) trashFolder(conn *session, op string) (string, error) {
	return c.specialFolder(conn, op, imap.MailboxAttrTrash, "trash")
}

// draftsFolder finds the drafts folder under the same rules as trashFolder.
func (c *Client) draftsFolder(conn *session, op string) (string, error) {
	return c.specialFolder(conn, op, imap.MailboxAttrDrafts, "drafts")
}

// sentFolder finds the Sent folder under the same rules as trashFolder. It is resolved before anything is
// sent, so a mailbox without a usable Sent folder never sends.
func (c *Client) sentFolder(conn *session, op string) (string, error) {
	return c.specialFolder(conn, op, imap.MailboxAttrSent, "sent")
}

// specialFolder finds the one folder for what: named by the connection, else marked with attr.
func (c *Client) specialFolder(conn *session, op string, attr imap.MailboxAttr, what string) (string, error) {
	if name := c.scope.named[what]; name != "" {
		return c.namedFolder(conn, op, name, what)
	}
	refusal := invalidRequest("the " + what + " folder of this mailbox cannot be identified as one folder inside the " +
		"targets of this connection")
	unmarked := refusal
	if c.service.NamedFolders {
		refusal = invalidRequest("no single folder inside the targets of this connection is marked as the " + what +
			" folder and the connection names none, so nothing was changed; a person can name it with a " + what +
			"/PATH target")
		unmarked = invalidRequest(c.service.Name + " does not offer SPECIAL-USE and the connection names no " + what +
			" folder, so nothing was changed; a person can name it with a " + what + "/PATH target")
	}
	if !conn.client.Caps().Has(imap.CapSpecialUse) {
		return "", unmarked
	}
	listed, err := conn.client.List("", "*", &imap.ListOptions{ReturnSpecialUse: true}).Collect()
	if err != nil {
		return "", c.service.failure(op, err)
	}
	found := map[string]string{} // name -> the hierarchy delimiter of that LIST answer
	for _, data := range listed {
		if slices.Contains(data.Attrs, attr) {
			found[normalizeFolder(data.Mailbox)] = string(data.Delim)
		}
	}
	if len(found) != 1 {
		return "", refusal
	}
	for name, delim := range found {
		if validFolderName(name) && c.scope.allowsFolderDelim(name, delim) {
			conn.learnDelim(delim)
			return name, nil
		}
	}
	return "", refusal
}

// namedFolder proves that the folder the connection names exists, can be selected, and lies inside the targets,
// before anything is changed. The name holds no wildcard, so LIST asks for exactly that folder.
func (c *Client) namedFolder(conn *session, op, name, what string) (string, error) {
	refusal := invalidRequest("the " + what + " folder this connection names does not exist, cannot be selected, or " +
		"is outside its targets, so nothing was changed")
	if !c.scope.allowsFolder(name) {
		return "", refusal
	}
	listed, err := conn.client.List("", name, nil).Collect()
	if err != nil {
		return "", c.service.failure(op, err)
	}
	for _, data := range listed {
		delim := ""
		if data.Delim != 0 {
			delim = string(data.Delim)
		}
		if normalizeFolder(data.Mailbox) != name || slices.Contains(data.Attrs, imap.MailboxAttrNoSelect) ||
			slices.Contains(data.Attrs, imap.MailboxAttrNonExistent) || !c.scope.allowsFolderDelim(name, delim) {
			continue
		}
		conn.learnDelim(delim)
		return name, nil
	}
	return "", refusal
}

// learnDelim keeps the hierarchy delimiter a LIST answer reported, so folderOK need not ask again.
func (s *session) learnDelim(delim string) {
	if !s.delimKnown {
		s.delimKnown, s.delim = true, delim
	}
}
