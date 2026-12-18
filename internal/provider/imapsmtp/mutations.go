package imapsmtp

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Every mutation sends one changing request after its reading preparation (folder opened with SELECT,
// UIDVALIDITY compared, message loaded through the sender list). A result nobody can read is never retried.
const (
	// uncertain is appended to a failure of a change whose request may have reached the server.
	uncertain = "; the change may have been applied, read the message before repeating it"
	// markedDeleted is appended when the expunge step failed after the message was marked deleted.
	markedDeleted = "; the message may be marked as deleted without being removed, check it before repeating"
)

// mailFlags are the only flags a tool may change. The argument names them; the IMAP flag never comes from
// an argument.
var mailFlags = map[string]imap.Flag{"seen": imap.FlagSeen, "flagged": imap.FlagFlagged}

// MessageState names the message a change was made to, in the folder it was in.
type MessageState struct {
	Folder      string `json:"folder"`
	UIDValidity uint32 `json:"uidvalidity"`
	UID         uint32 `json:"uid"`
}

// FlagResult is the answer of messages.flag.
type FlagResult struct {
	MessageState
	Flag  string   `json:"flag"`
	Set   bool     `json:"set"`
	Flags []string `json:"flags,omitempty"`
}

// MoveResult is the answer of messages.move and messages.delete.
type MoveResult struct {
	MessageState
	Destination            string `json:"destination"`
	DestinationUIDValidity uint32 `json:"destination_uidvalidity,omitempty"`
	DestinationUID         uint32 `json:"destination_uid,omitempty"`
}

type flagInput struct {
	refArgumentsInput
	Flag string `json:"flag"`
	Set  *bool  `json:"set"`
}

type moveInput struct {
	refArgumentsInput
	Destination string `json:"destination"`
}

func stateOf(ref messageRef) MessageState {
	return MessageState{Folder: ref.folder, UIDValidity: ref.uidValidity, UID: ref.uid}
}

// checkFlag validates a flag change without any network access.
func (s scope) checkFlag(input flagInput) (messageRef, imap.Flag, bool, error) {
	ref, err := s.checkRef(input.refArgumentsInput)
	if err != nil {
		return messageRef{}, "", false, err
	}
	flag, ok := mailFlags[input.Flag]
	if !ok || input.Set == nil {
		return messageRef{}, "", false, invalidRequest("flag must be seen or flagged, and set must be true or false")
	}
	return ref, flag, *input.Set, nil
}

// checkMove validates a move without any network access: the destination is a literal folder name inside
// the connection's folder targets and differs from the source.
func (s scope) checkMove(input moveInput) (messageRef, string, error) {
	ref, err := s.checkRef(input.refArgumentsInput)
	if err != nil {
		return messageRef{}, "", err
	}
	if !validFolderName(input.Destination) {
		return messageRef{}, "", invalidRequest("destination must be one literal folder name, without wildcards or control characters")
	}
	if !s.allowsFolder(input.Destination) {
		return messageRef{}, "", invalidRequest("destination is outside the targets of this connection")
	}
	destination := normalizeFolder(input.Destination)
	if destination == ref.folder {
		return messageRef{}, "", invalidRequest("destination must differ from folder")
	}
	return ref, destination, nil
}

func (s *Service) InvokeMessagesFlag(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input flagInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("flag message", "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	ref, flag, set, err := bound.checkFlag(input)
	if err != nil {
		return nil, err
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.FlagMessage(ctx, ref, input.Flag, flag, set)
}

func (s *Service) InvokeMessagesMove(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input moveInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("move message", "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	ref, destination, err := bound.checkMove(input)
	if err != nil {
		return nil, err
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.MoveMessage(ctx, ref, destination)
}

func (s *Service) InvokeMessagesDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input refArgumentsInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("delete message", "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	ref, err := bound.checkRef(input)
	if err != nil {
		return nil, err
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.DeleteMessage(ctx, ref)
}

func (s *Service) InvokeMessagesExpunge(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input refArgumentsInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("expunge message", "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	ref, err := bound.checkRef(input)
	if err != nil {
		return nil, err
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.ExpungeMessage(ctx, ref)
}

// changeFailure normalises a failure of a changing request. A tagged NO or BAD is a refusal that changed
// nothing; anything else (a timeout, a dropped connection, an unreadable answer, BYE) leaves the outcome
// unknown, and the message says so. failure keeps the server's answer in Original.
func (s *Service) changeFailure(op string, err error, suffix string) error {
	var imapErr *imap.Error
	if errors.As(err, &imapErr) && imapErr.Type != imap.StatusResponseTypeBye {
		return s.failure(op, err)
	}
	normalised := s.failure(op, err)
	var providerErr *provider.Error
	if errors.As(normalised, &providerErr) {
		providerErr.Message += suffix
	}
	return normalised
}

// withSuffix normalises a failure and always adds suffix, for a step that follows an earlier change.
func (s *Service) withSuffix(op string, err error, suffix string) error {
	normalised := s.failure(op, err)
	var providerErr *provider.Error
	if errors.As(normalised, &providerErr) {
		providerErr.Message += suffix
	}
	return normalised
}

// openForChange opens the folder with SELECT, compares the UIDVALIDITY, and applies the sender list to the
// message. Nothing here changes a flag: the folder is selected without a changing command and the message
// is read through ENVELOPE and BODYSTRUCTURE only.
func (c *Client) openForChange(conn *session, op string, ref messageRef) error {
	if err := conn.folderOK(op, ref.folder); err != nil {
		return err
	}
	selected, err := conn.client.Select(ref.folder, nil).Wait()
	if err != nil {
		return c.service.failure(op, err)
	}
	if selected.UIDValidity != ref.uidValidity {
		return invalidRequest("uidvalidity no longer matches this folder; list the folder again")
	}
	_, err = c.load(conn, op, ref)
	return err
}

func (s *Service) unsupported(op, what string) error {
	return provider.Fail(op, s.Name+" does not offer "+what+", so nothing was changed")
}

// FlagMessage sets or removes one flag with a single STORE.
func (c *Client) FlagMessage(ctx context.Context, ref messageRef, name string, flag imap.Flag,
	set bool) (*FlagResult, error) {
	const op = "flag message"
	conn, err := c.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	if err := c.openForChange(conn, op, ref); err != nil {
		return nil, err
	}
	storeOp := imap.StoreFlagsDel
	if set {
		storeOp = imap.StoreFlagsAdd
	}
	uid := imap.UID(ref.uid)
	buffers, err := conn.client.Store(imap.UIDSetNum(uid),
		&imap.StoreFlags{Op: storeOp, Flags: []imap.Flag{flag}}, nil).Collect()
	if err != nil {
		return nil, c.service.changeFailure(op, err, uncertain)
	}
	result := &FlagResult{MessageState: stateOf(ref), Flag: name, Set: set}
	for _, buffer := range buffers {
		if buffer.UID != 0 && buffer.UID != uid {
			continue
		}
		for i, f := range buffer.Flags {
			if i >= maxFlags {
				break
			}
			result.Flags = append(result.Flags, clean(string(f), maxFlagText))
		}
	}
	return result, nil
}

// MoveMessage moves one message with a single UID MOVE. A server without MOVE is refused, since the
// library's fallback would copy, mark, and expunge in several requests.
func (c *Client) MoveMessage(ctx context.Context, ref messageRef, destination string) (*MoveResult, error) {
	const op = "move message"
	conn, err := c.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	if !conn.client.Caps().Has(imap.CapMove) {
		return nil, c.service.unsupported(op, "MOVE")
	}
	if err := conn.folderOK(op, destination); err != nil {
		return nil, err
	}
	if err := c.openForChange(conn, op, ref); err != nil {
		return nil, err
	}
	return c.moveSelected(conn, op, ref, destination)
}

// moveSelected sends the one UID MOVE of the message in the selected folder.
func (c *Client) moveSelected(conn *session, op string, ref messageRef, destination string) (*MoveResult, error) {
	data, err := conn.client.Move(imap.UIDSetNum(imap.UID(ref.uid)), destination).Wait()
	if err != nil {
		return nil, c.service.changeFailure(op, err, uncertain)
	}
	result := &MoveResult{MessageState: stateOf(ref), Destination: destination}
	if data != nil {
		if uids, ok := data.DestUIDs.(imap.UIDSet); ok {
			if nums, ok := uids.Nums(); ok && len(nums) == 1 {
				result.DestinationUID, result.DestinationUIDValidity = uint32(nums[0]), data.UIDValidity
			}
		}
	}
	return result, nil
}

// trashFolder finds the one folder the server marks \Trash. A mailbox with none or several, a server
// without SPECIAL-USE, and a trash folder outside the connection's folder targets are all refused alike; a
// name is never guessed.
func (c *Client) trashFolder(conn *session, op string) (string, error) {
	return c.specialFolder(conn, op, imap.MailboxAttrTrash, "trash")
}

// draftsFolder finds the one folder the server marks \Drafts, under the same rules as trashFolder.
func (c *Client) draftsFolder(conn *session, op string) (string, error) {
	return c.specialFolder(conn, op, imap.MailboxAttrDrafts, "drafts")
}

// specialFolder finds the one folder the server marks with attr; what names it in the refusal.
func (c *Client) specialFolder(conn *session, op string, attr imap.MailboxAttr, what string) (string, error) {
	refusal := invalidRequest("the " + what + " folder of this mailbox cannot be identified as one folder inside the " +
		"targets of this connection")
	if !conn.client.Caps().Has(imap.CapSpecialUse) {
		return "", refusal
	}
	listed, err := conn.client.List("", "*", &imap.ListOptions{ReturnSpecialUse: true}).Collect()
	if err != nil {
		return "", c.service.failure(op, err)
	}
	found := map[string]string{} // name -> the hierarchy delimiter of that LIST answer
	for _, data := range listed {
		for _, a := range data.Attrs {
			if a == attr {
				found[normalizeFolder(data.Mailbox)] = string(data.Delim)
			}
		}
	}
	if len(found) != 1 {
		return "", refusal
	}
	for name, delim := range found {
		if validFolderName(name) && c.scope.allowsFolderDelim(name, delim) {
			if !conn.delimKnown {
				conn.delimKnown, conn.delim = true, delim
			}
			return name, nil
		}
	}
	return "", refusal
}

// DeleteMessage moves one message into the trash folder with a single UID MOVE.
func (c *Client) DeleteMessage(ctx context.Context, ref messageRef) (*MoveResult, error) {
	const op = "delete message"
	conn, err := c.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	if !conn.client.Caps().Has(imap.CapMove) {
		return nil, c.service.unsupported(op, "MOVE")
	}
	trash, err := c.trashFolder(conn, op)
	if err != nil {
		return nil, err
	}
	if trash == ref.folder {
		return nil, invalidRequest("the message is already in the trash folder; use messages.expunge to remove it for good")
	}
	if err := c.openForChange(conn, op, ref); err != nil {
		return nil, err
	}
	return c.moveSelected(conn, op, ref, trash)
}

// ExpungeMessage removes one message for good: it marks the message \Deleted and expunges its UID alone
// with UID EXPUNGE. A server without UIDPLUS is refused before anything is sent, since a plain EXPUNGE
// would also remove every other message marked deleted in the folder.
func (c *Client) ExpungeMessage(ctx context.Context, ref messageRef) (*MessageState, error) {
	const op = "expunge message"
	conn, err := c.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	if !conn.client.Caps().Has(imap.CapUIDPlus) {
		return nil, c.service.unsupported(op, "UID EXPUNGE (UIDPLUS)")
	}
	if err := c.openForChange(conn, op, ref); err != nil {
		return nil, err
	}
	if err := expungeSelected(conn, op, ref, "", false); err != nil {
		return nil, err
	}
	state := stateOf(ref)
	return &state, nil
}

// expungeSelected removes the one UID of ref from the selected folder: it marks it \Deleted and expunges
// that UID alone. By default an unclear failure of the mark says the change may have been applied and a
// failure of the expunge says the message may be marked deleted. A caller that has already changed something
// passes its own suffix, which then ends every failure of either step.
func expungeSelected(conn *session, op string, ref messageRef, after string, afterChange bool) error {
	set := imap.UIDSetNum(imap.UID(ref.uid))
	storeSuffix, expungeSuffix := uncertain, markedDeleted
	if afterChange {
		storeSuffix, expungeSuffix = after, after
	}
	err := conn.client.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true,
		Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close()
	if err != nil {
		if afterChange {
			return conn.service.withSuffix(op, err, storeSuffix)
		}
		return conn.service.changeFailure(op, err, storeSuffix)
	}
	if _, err := conn.client.UIDExpunge(set).Collect(); err != nil {
		return conn.service.withSuffix(op, err, expungeSuffix)
	}
	return nil
}
