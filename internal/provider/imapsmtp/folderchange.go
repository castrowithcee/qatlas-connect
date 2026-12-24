package imapsmtp

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// The folder changes. Each checks what it can before any secret is read, reads the folder tree of the mailbox,
// and sends one CREATE, RENAME, DELETE, or UID COPY that is never repeated.
const (
	uncertainFolder = "; the change may have been applied, list the folders before repeating it"
	uncertainCopy   = "; the copy may have been made, list the destination folder before repeating it"

	protectedFolder = "INBOX and the trash, drafts, and Sent folders, and every folder above them, cannot be " +
		"renamed or deleted, so nothing was changed"
)

// FolderResult is the answer of folders.create, folders.rename, and folders.delete.
type FolderResult struct {
	Folder   string  `json:"folder"`
	NewName  string  `json:"new_name,omitempty"`
	Messages *uint32 `json:"messages,omitempty"`
}

type folderInput struct {
	Folder   string  `json:"folder"`
	NewName  string  `json:"new_name"`
	Messages *uint32 `json:"messages"`
}

func outsideTargets(what string) error {
	return invalidRequest(what + " is outside the targets of this connection, so nothing was changed; a person " +
		"can admit it with a folder/PATH target")
}

// checkName validates a folder name a tool may create or change, without any network access.
func (s scope) checkName(name, what string) (string, error) {
	if !validFolderName(name) {
		return "", invalidRequest(what + " must be one literal folder name of at most 255 bytes, without wildcards " +
			"or control characters")
	}
	if !s.allowsFolder(name) {
		return "", outsideTargets(what)
	}
	return normalizeFolder(name), nil
}

// protectedName reports whether name is INBOX or a folder the connection names for a task.
func (s scope) protectedName(name string) bool {
	if strings.EqualFold(name, "INBOX") {
		return true
	}
	for _, named := range s.named {
		if InboxFolded(named) == InboxFolded(name) {
			return true
		}
	}
	return false
}

// checkChange validates the folder of a rename or delete.
func (s scope) checkChange(name string) (string, error) {
	folder, err := s.checkName(name, "folder")
	if err != nil {
		return "", err
	}
	if s.protectedName(folder) {
		return "", invalidRequest(protectedFolder)
	}
	return folder, nil
}

// folderTree is every folder of the mailbox, read once for a change.
type folderTree struct {
	delim string
	attrs map[string][]imap.MailboxAttr
}

// readTree lists all folders, with the SPECIAL-USE marks where the server offers them.
func (c *Client) readTree(conn *session, op string) (*folderTree, error) {
	var options *imap.ListOptions
	if conn.client.Caps().Has(imap.CapSpecialUse) {
		options = &imap.ListOptions{ReturnSpecialUse: true}
	}
	listed, err := conn.client.List("", "*", options).Collect()
	if err != nil {
		return nil, c.service.failure(op, err)
	}
	tree := &folderTree{attrs: map[string][]imap.MailboxAttr{}}
	for _, data := range listed {
		if data.Delim != 0 {
			tree.delim = string(data.Delim)
		}
		tree.attrs[normalizeFolder(data.Mailbox)] = data.Attrs
	}
	conn.learnDelim(tree.delim)
	return tree, nil
}

// subtree returns name and every folder below it.
func (t *folderTree) subtree(name string) []string {
	found := []string{name}
	for other := range t.attrs {
		if parentOf(other, t.delim)(name) {
			found = append(found, other)
		}
	}
	return found
}

// protected reports whether the folder is protected from a rename or delete: by its name or the server's mark.
func (t *folderTree) protected(s scope, name string) bool {
	return s.protectedName(name) || slices.ContainsFunc(t.attrs[name], func(attr imap.MailboxAttr) bool {
		return strings.EqualFold(string(attr), string(imap.MailboxAttrTrash)) ||
			strings.EqualFold(string(attr), string(imap.MailboxAttrDrafts)) ||
			strings.EqualFold(string(attr), string(imap.MailboxAttrSent))
	})
}

// containsProtected reports whether name is protected or lies above a protected folder. A folder the connection
// names counts whether the server lists it or not.
func (t *folderTree) containsProtected(s scope, name string) bool {
	if slices.ContainsFunc(t.subtree(name), func(f string) bool { return t.protected(s, f) }) {
		return true
	}
	for _, named := range s.named {
		if parentOf(InboxFolded(named), t.delim)(InboxFolded(name)) {
			return true
		}
	}
	return false
}

// checkNew validates a name to be created against the delimiter and the folders that exist: no empty level,
// inside the targets, not there yet, and every parent the server would create along with it inside them too.
func (t *folderTree) checkNew(s scope, name, what string) error {
	levels := []string{name}
	if t.delim != "" {
		levels = strings.Split(name, t.delim)
	}
	if slices.Contains(levels, "") {
		return invalidRequest(what + " must not hold an empty level, so nothing was changed")
	}
	if !s.allowsFolderDelim(name, t.delim) {
		return outsideTargets(what)
	}
	if _, exists := t.attrs[name]; exists {
		return invalidRequest("a folder of that name already exists, so nothing was changed")
	}
	for i := 1; i < len(levels); i++ {
		parent := normalizeFolder(strings.Join(levels[:i], t.delim))
		if _, exists := t.attrs[parent]; !exists && !s.allowsFolderDelim(parent, t.delim) {
			return outsideTargets("a parent folder of " + what)
		}
	}
	return nil
}

// checkExisting proves that the folder of a change exists inside the targets.
func (t *folderTree) checkExisting(s scope, name string) error {
	if !s.allowsFolderDelim(name, t.delim) {
		return outsideTargets("folder")
	}
	if _, exists := t.attrs[name]; !exists {
		return invalidRequest("this folder does not exist, so nothing was changed")
	}
	return nil
}

// checkRename refuses a rename that touches a protected folder, or takes any folder out of the reach of the
// connection or into an exclusion.
func (t *folderTree) checkRename(s scope, from, to string) error {
	if err := t.checkExisting(s, from); err != nil {
		return err
	}
	if t.containsProtected(s, from) {
		return invalidRequest(protectedFolder)
	}
	if parentOf(to, t.delim)(from) {
		return invalidRequest("new_name must not lie below folder")
	}
	if err := t.checkNew(s, to, "new_name"); err != nil {
		return err
	}
	for _, folder := range t.subtree(from) {
		if !s.allowsFolderDelim(folder, t.delim) || !s.allowsFolderDelim(to+folder[len(from):], t.delim) {
			return invalidRequest("this rename would move a folder that this connection may not change, or take " +
				"one out of its targets, so nothing was changed")
		}
	}
	return nil
}

// folderCall reads the arguments and the scope of a folder change.
func (s *Service) folderCall(resolved *config.Resolved, op string, raw json.RawMessage) (scope, folderInput, error) {
	var input folderInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return scope{}, input, provider.Fail(op, "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	return bound, input, err
}

// withTree opens one session for a folder change and reads the folder tree.
func (s *Service) withTree(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, op string, change func(*Client, *session, *folderTree) (any, error)) (any, error) {
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	conn, err := client.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	tree, err := client.readTree(conn, op)
	if err != nil {
		return nil, err
	}
	return change(client, conn, tree)
}

func (s *Service) InvokeFoldersCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create folder"
	bound, input, err := s.folderCall(resolved, op, raw)
	if err != nil {
		return nil, err
	}
	name, err := bound.checkName(input.Folder, "folder")
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(name, "INBOX") {
		return nil, invalidRequest("INBOX already exists, so nothing was changed")
	}
	return s.withTree(ctx, resolved, secrets, red, op, func(c *Client, conn *session, tree *folderTree) (any, error) {
		if err := tree.checkNew(c.scope, name, "folder"); err != nil {
			return nil, err
		}
		if err := conn.client.Create(name, nil).Wait(); err != nil {
			return nil, s.changeFailure(op, err, uncertainFolder)
		}
		return &FolderResult{Folder: name}, nil
	})
}

func (s *Service) InvokeFoldersRename(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "rename folder"
	bound, input, err := s.folderCall(resolved, op, raw)
	if err != nil {
		return nil, err
	}
	from, err := bound.checkChange(input.Folder)
	if err != nil {
		return nil, err
	}
	to, err := bound.checkName(input.NewName, "new_name")
	if err != nil {
		return nil, err
	}
	if from == to || strings.EqualFold(to, "INBOX") {
		return nil, invalidRequest("new_name must differ from folder and must not be INBOX")
	}
	return s.withTree(ctx, resolved, secrets, red, op, func(c *Client, conn *session, tree *folderTree) (any, error) {
		if err := tree.checkRename(c.scope, from, to); err != nil {
			return nil, err
		}
		if err := conn.client.Rename(from, to, nil).Wait(); err != nil {
			return nil, s.changeFailure(op, err, uncertainFolder)
		}
		return &FolderResult{Folder: from, NewName: to}, nil
	})
}

func (s *Service) InvokeFoldersDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "delete folder"
	bound, input, err := s.folderCall(resolved, op, raw)
	if err != nil {
		return nil, err
	}
	name, err := bound.checkChange(input.Folder)
	if err != nil {
		return nil, err
	}
	if input.Messages == nil {
		return nil, invalidRequest("messages must be the number of messages in the folder")
	}
	return s.withTree(ctx, resolved, secrets, red, op, func(c *Client, conn *session, tree *folderTree) (any, error) {
		return c.deleteFolder(conn, op, tree, name, *input.Messages)
	})
}

// deleteFolder removes a folder without subfolders that holds exactly the confirmed number of messages.
func (c *Client) deleteFolder(conn *session, op string, tree *folderTree, name string, confirmed uint32) (any, error) {
	if err := tree.checkExisting(c.scope, name); err != nil {
		return nil, err
	}
	if tree.containsProtected(c.scope, name) {
		return nil, invalidRequest(protectedFolder)
	}
	if len(tree.subtree(name)) > 1 {
		return nil, invalidRequest("this folder has folders below it, which deleting it would not remove, so " +
			"nothing was changed")
	}
	status, err := conn.client.Status(name, &imap.StatusOptions{NumMessages: true}).Wait()
	if err != nil {
		return nil, c.service.failure(op, err)
	}
	if status.NumMessages == nil {
		return nil, c.service.unsupported(op, "the number of messages of this folder")
	}
	count := *status.NumMessages
	if count != confirmed {
		return nil, invalidRequest("the folder holds " + strconv.FormatUint(uint64(count), 10) + " messages, not " +
			"the number given, so nothing was changed")
	}
	// Deleting would also destroy the messages a sender list hides.
	if count > 0 && len(c.scope.senders)+len(c.scope.exSenders) > 0 {
		return nil, invalidRequest("this connection is limited by sender, so it deletes only an empty folder; " +
			"nothing was changed")
	}
	if err := conn.client.Delete(name).Wait(); err != nil {
		return nil, c.service.changeFailure(op, err, uncertainFolder)
	}
	return &FolderResult{Folder: name, Messages: &count}, nil
}

// folderDeleteSummary phrases what a confirmed folders.delete does; the number comes first so that a long
// name never pushes it out of the bounded text.
func folderDeleteSummary(raw json.RawMessage) string {
	var input folderInput
	if json.Unmarshal(raw, &input) != nil || input.Messages == nil {
		return ""
	}
	return fmt.Sprintf("Delete for good a mail folder and the %d messages in it: %q", *input.Messages, input.Folder)
}

func (s *Service) InvokeMessagesCopy(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "copy message"
	var input moveInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail(op, "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	for _, name := range []struct{ what, value string }{{"folder", input.Folder}, {"destination", input.Destination}} {
		if _, err := bound.checkName(name.value, name.what); err != nil {
			return nil, err
		}
	}
	ref, destination, err := bound.checkMove(input)
	if err != nil {
		return nil, err
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.CopyMessage(ctx, ref, destination)
}

// CopyMessage copies one message with a single UID COPY.
func (c *Client) CopyMessage(ctx context.Context, ref messageRef, destination string) (*MoveResult, error) {
	const op = "copy message"
	conn, err := c.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	if err := conn.folderOK(op, destination); err != nil {
		return nil, err
	}
	if err := c.openForChange(conn, op, ref); err != nil {
		return nil, err
	}
	data, err := conn.client.Copy(imap.UIDSetNum(imap.UID(ref.uid)), destination).Wait()
	if err != nil {
		return nil, c.service.changeFailure(op, err, uncertainCopy)
	}
	result := &MoveResult{MessageState: stateOf(ref), Destination: destination}
	if data != nil {
		if nums, ok := data.DestUIDs.Nums(); ok && len(nums) == 1 {
			result.DestinationUID, result.DestinationUIDValidity = uint32(nums[0]), data.UIDValidity
		}
	}
	return result, nil
}
