package imapsmtp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	// draftReplaced is appended when the new draft of drafts.update was stored and the old one may remain.
	draftReplaced = "; the new draft was created%s, but the old draft may still exist or may be marked as " +
		"deleted without being removed; check the drafts folder and remove the old draft with drafts.delete " +
		"before repeating"
	// draftUncertainUpdate is appended when the APPEND of drafts.update has an unknown outcome.
	draftUncertainUpdate = "; the new draft may have been created while the old draft still exists, read the " +
		"drafts folder before repeating"
)

// DraftResult is the answer of drafts.create and drafts.update. It never carries message content.
type DraftResult struct {
	Folder      string            `json:"folder"`
	UIDValidity uint32            `json:"uidvalidity,omitempty"`
	UID         uint32            `json:"uid,omitempty"`
	Size        int64             `json:"size"`
	ReplacedUID uint32            `json:"replaced_uid,omitempty"`
	Attachments []DraftAttachment `json:"attachments"`
}

type draftAttachmentInput struct {
	Name        *string `json:"name"`
	LocalPath   *string `json:"local_path"`
	Content     *string `json:"content_base64"`
	ContentType string  `json:"content_type"`
}

type draftFieldsInput struct {
	To          []string               `json:"to"`
	Cc          []string               `json:"cc"`
	Bcc         []string               `json:"bcc"`
	Subject     string                 `json:"subject"`
	Body        string                 `json:"body"`
	Attachments []draftAttachmentInput `json:"attachments"`
}

type draftUpdateInput struct {
	refArgumentsInput
	draftFieldsInput
}

// draftPlan is a built draft, ready to be appended.
type draftPlan struct {
	raw         []byte
	attachments []DraftAttachment
}

// timeout is the time the operation may take: longer for a message that carries a large attachment.
func (p *draftPlan) timeout() time.Duration {
	if len(p.raw) > draftTransferBytes {
		return transferTimeout
	}
	return defaultTimeout
}

func checkRecipients(to, cc, bcc []string) error {
	if len(to) == 0 {
		return invalidRequest("to needs at least one recipient")
	}
	if len(to)+len(cc)+len(bcc) > maxDraftRecipients {
		return invalidRequest("a draft may have at most 50 recipients in to, cc, and bcc together")
	}
	for _, list := range [][]string{to, cc, bcc} {
		for _, address := range list {
			if !validRecipient(address) {
				return invalidRequest("every recipient must be a plain email address without display name or control characters")
			}
		}
	}
	return nil
}

// readAttachment validates one attachment argument and reads its content: decoded from content_base64, or
// from a local file the connection releases for reading. remaining is what is left of the total.
func readAttachment(ctx context.Context, resolved *config.Resolved, index int, input draftAttachmentInput,
	remaining int64) (draftAttachment, error) {
	label := "attachment " + strconv.Itoa(index+1)
	source, err := localfile.UploadSource(input.LocalPath, input.Content)
	if err != nil {
		return draftAttachment{}, err
	}
	name := ""
	if input.Name != nil {
		name = *input.Name
		if !validFileName(name) {
			return draftAttachment{}, invalidRequest(label + ": name must be a file name without a path or control characters")
		}
	}
	var content []byte
	if source == localfile.SourceContent {
		content, err = inlineContent(label, name, *input.Content)
	} else {
		name, content, err = fileContent(ctx, resolved, label, name, *input.LocalPath, remaining)
	}
	if err != nil {
		return draftAttachment{}, err
	}
	if int64(len(content)) > remaining {
		return draftAttachment{}, invalidRequest(label + ": the attachments of a draft are limited to 15 MiB together")
	}
	contentType, ok := attachmentType(input.ContentType, name)
	if !ok {
		return draftAttachment{}, invalidRequest(label + ": content_type must be a plain type/subtype, not multipart or message")
	}
	return draftAttachment{name: name, contentType: contentType, content: content}, nil
}

// inlineContent decodes content_base64, which needs a name.
func inlineContent(label, name, encoded string) ([]byte, error) {
	if name == "" {
		return nil, invalidRequest(label + ": name is required with " + localfile.ContentArgument)
	}
	if len(encoded) > MaxDraftInlineBase64 {
		return nil, invalidRequest(label + ": inline content is limited to 4 MiB, use " + localfile.LocalPathArgument)
	}
	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, invalidRequest(label + ": " + localfile.ContentArgument + " is not valid base64")
	}
	if len(content) > maxDraftInline {
		return nil, invalidRequest(label + ": inline content is limited to 4 MiB, use " + localfile.LocalPathArgument)
	}
	return content, nil
}

// fileContent reads a released local file. An empty name becomes the name of the file.
func fileContent(ctx context.Context, resolved *config.Resolved, label, name, path string,
	remaining int64) (string, []byte, error) {
	upload, err := localfile.OpenUpload(ctx, resolved, path)
	if err != nil {
		return "", nil, err
	}
	defer upload.Close()
	if upload.FileSize() > remaining {
		return "", nil, invalidRequest(label + ": the attachments of a draft are limited to 15 MiB together")
	}
	content, err := provider.ReadUpload(ctx, upload)
	if err != nil {
		return "", nil, err
	}
	if name == "" {
		name = upload.FileName()
		if !validFileName(name) {
			return "", nil, invalidRequest(label + ": the local file name is not usable; pass name")
		}
	}
	return name, content, nil
}

// checkDraft validates the typed fields without any network access, reads the attachments, and builds the
// message. It runs before the credential is resolved, so a refusal costs no secret access and no I/O at the
// provider.
func (s scope) checkDraft(ctx context.Context, resolved *config.Resolved, input draftFieldsInput) (*draftPlan, error) {
	if !s.allowsSender(s.mailbox) {
		return nil, invalidRequest("the mailbox of this connection is outside its sender targets, so its drafts " +
			"could not be read back")
	}
	spec, err := s.messageSpec(ctx, resolved, input)
	if err != nil {
		return nil, err
	}
	raw, summary, err := spec.build()
	if err != nil {
		return nil, provider.Fail("build draft", err.Error())
	}
	return &draftPlan{raw: raw, attachments: summary}, nil
}

// messageSpec validates the typed fields of a draft or an outgoing message and reads the attachments.
func (s scope) messageSpec(ctx context.Context, resolved *config.Resolved, input draftFieldsInput) (draftSpec, error) {
	if err := checkRecipients(input.To, input.Cc, input.Bcc); err != nil {
		return draftSpec{}, err
	}
	if !validSubject(input.Subject) {
		return draftSpec{}, invalidRequest("subject must be at most 256 characters without control characters")
	}
	if len(input.Body) > maxDraftBody || !utf8.ValidString(input.Body) || strings.ContainsRune(input.Body, 0) {
		return draftSpec{}, invalidRequest("body must be valid UTF-8 text of at most 256 KiB")
	}
	if len(input.Attachments) > maxDraftAttachments {
		return draftSpec{}, invalidRequest("a draft may have at most 10 attachments")
	}
	spec := draftSpec{from: s.mailbox, to: input.To, cc: input.Cc, bcc: input.Bcc, subject: input.Subject, body: input.Body}
	remaining := int64(maxDraftTotalBytes)
	for i, attachment := range input.Attachments {
		read, err := readAttachment(ctx, resolved, i, attachment, remaining)
		if err != nil {
			return draftSpec{}, err
		}
		remaining -= int64(len(read.content))
		spec.attachments = append(spec.attachments, read)
	}
	return spec, nil
}

func (s *Service) InvokeDraftsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input draftFieldsInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("create draft", "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	plan, err := bound.checkDraft(ctx, resolved, input)
	if err != nil {
		return nil, err
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.CreateDraft(ctx, plan)
}

func (s *Service) InvokeDraftsUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input draftUpdateInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("update draft", "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	ref, err := bound.checkRef(input.refArgumentsInput)
	if err != nil {
		return nil, err
	}
	plan, err := bound.checkDraft(ctx, resolved, input.draftFieldsInput)
	if err != nil {
		return nil, err
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.UpdateDraft(ctx, ref, plan)
}

func (s *Service) InvokeDraftsDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input refArgumentsInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("delete draft", "the validated arguments could not be read")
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
	return client.DeleteDraft(ctx, ref)
}

// appendDraft stores the message in folder with one APPEND and the flag \Draft. Its failure is a change
// failure: after a timeout or a dropped connection the draft may exist.
func appendDraft(conn *session, folder string, raw []byte, suffix string, op string) (*imap.AppendData, error) {
	return appendWithFlag(conn, folder, raw, imap.FlagDraft, suffix, op)
}

// appendWithFlag stores the message in folder with one APPEND and one flag.
func appendWithFlag(conn *session, folder string, raw []byte, flag imap.Flag, suffix string,
	op string) (*imap.AppendData, error) {
	command := conn.client.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: []imap.Flag{flag}})
	if _, err := command.Write(raw); err != nil {
		_ = command.Close()
		return nil, conn.service.changeFailure(op, err, suffix)
	}
	if err := command.Close(); err != nil {
		return nil, conn.service.changeFailure(op, err, suffix)
	}
	data, err := command.Wait()
	if err != nil {
		return nil, conn.service.changeFailure(op, err, suffix)
	}
	return data, nil
}

func hasDraftFlag(flags []imap.Flag) bool {
	for _, flag := range flags {
		if strings.EqualFold(string(flag), string(imap.FlagDraft)) {
			return true
		}
	}
	return false
}

// openDraft finds the drafts folder, requires the reference to name it, opens it with SELECT, compares the
// UIDVALIDITY, and reads the message through the sender list. A message without the flag \Draft answers
// not-found exactly like a missing UID, so no other message can be reached through a draft tool.
func (c *Client) openDraft(conn *session, op string, ref messageRef) (*loadedMessage, error) {
	folder, err := c.draftsFolder(conn, op)
	if err != nil {
		return nil, err
	}
	if folder != ref.folder {
		return nil, invalidRequest("folder is not the drafts folder of this mailbox")
	}
	selected, err := conn.client.Select(ref.folder, nil).Wait()
	if err != nil {
		return nil, c.service.failure(op, err)
	}
	if selected.UIDValidity != ref.uidValidity {
		return nil, invalidRequest("uidvalidity no longer matches this folder; list the folder again")
	}
	loaded, err := c.load(conn, op, ref)
	if err != nil {
		return nil, err
	}
	if !hasDraftFlag(loaded.flags) {
		return nil, c.service.errNoSuchMessage(op)
	}
	return loaded, nil
}

func draftResult(folder string, data *imap.AppendData, plan *draftPlan) *DraftResult {
	result := &DraftResult{Folder: folder, Size: int64(len(plan.raw)), Attachments: plan.attachments}
	if data != nil {
		result.UID, result.UIDValidity = uint32(data.UID), data.UIDValidity
	}
	return result
}

// CreateDraft stores a new draft in the drafts folder with one APPEND.
func (c *Client) CreateDraft(ctx context.Context, plan *draftPlan) (*DraftResult, error) {
	const op = "create draft"
	conn, err := c.connectWithin(ctx, op, plan.timeout())
	if err != nil {
		return nil, err
	}
	defer conn.close()
	folder, err := c.draftsFolder(conn, op)
	if err != nil {
		return nil, err
	}
	data, err := appendDraft(conn, folder, plan.raw, uncertain, op)
	if err != nil {
		return nil, err
	}
	return draftResult(folder, data, plan), nil
}

// UpdateDraft replaces one draft: it stores the new draft with one APPEND and then removes the old UID with
// UID STORE and UID EXPUNGE for that UID alone. UIDPLUS is required and checked before anything is written.
// When the removal fails, the error says the new draft exists and the old one may remain; nothing is repeated.
func (c *Client) UpdateDraft(ctx context.Context, ref messageRef, plan *draftPlan) (*DraftResult, error) {
	const op = "update draft"
	conn, err := c.connectWithin(ctx, op, plan.timeout())
	if err != nil {
		return nil, err
	}
	defer conn.close()
	if !conn.client.Caps().Has(imap.CapUIDPlus) {
		return nil, c.service.unsupported(op, "UID EXPUNGE (UIDPLUS)")
	}
	if _, err := c.openDraft(conn, op, ref); err != nil {
		return nil, err
	}
	data, err := appendDraft(conn, ref.folder, plan.raw, draftUncertainUpdate, op)
	if err != nil {
		return nil, err
	}
	known := ""
	if data != nil && data.UID != 0 {
		known = " as uid " + strconv.FormatUint(uint64(data.UID), 10)
	}
	if err := expungeSelected(conn, op, ref, fmt.Sprintf(draftReplaced, known), true); err != nil {
		return nil, err
	}
	result := draftResult(ref.folder, data, plan)
	result.ReplacedUID = ref.uid
	return result, nil
}

// DeleteDraft removes one draft for good with UID EXPUNGE for its UID alone.
func (c *Client) DeleteDraft(ctx context.Context, ref messageRef) (*MessageState, error) {
	const op = "delete draft"
	conn, err := c.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	if !conn.client.Caps().Has(imap.CapUIDPlus) {
		return nil, c.service.unsupported(op, "UID EXPUNGE (UIDPLUS)")
	}
	if _, err := c.openDraft(conn, op, ref); err != nil {
		return nil, err
	}
	if err := expungeSelected(conn, op, ref, "", false); err != nil {
		return nil, err
	}
	state := stateOf(ref)
	return &state, nil
}
