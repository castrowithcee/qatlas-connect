package imapsmtp

import (
	"context"
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	maxReferences = 20
	// maxMessageID bounds a Message-ID: 200 characters before and after the at sign plus the brackets and the at sign.
	maxMessageID = 403
	// maxSendBytes is the largest message that is sent, the limit common mail services accept.
	maxSendBytes = 25 << 20
	// copyNote is returned when the message was sent but the copy in the Sent folder is not confirmed.
	copyNote = "the message was sent; storing the copy in the Sent folder failed or has an unknown outcome, so the " +
		"copy may be missing; check the Sent folder and do not send the message again"
)

// messageIDPattern is one Message-ID: an id-left and an id-right of atext characters and dots, in angle brackets.
var messageIDPattern = regexp.MustCompile("^<[A-Za-z0-9!#$%&'*+/=?^_`{|}~.-]{1,200}@[A-Za-z0-9.-]{1,200}>$")

func validMessageID(id string) bool {
	return len(id) <= maxMessageID && messageIDPattern.MatchString(id)
}

// SendResult is the answer of messages.send and drafts.send. It never carries message content.
type SendResult struct {
	MessageID       string            `json:"message_id"`
	Recipients      int               `json:"recipients"`
	Size            int64             `json:"size"`
	CopyStored      bool              `json:"copy_stored"`
	SentFolder      string            `json:"sent_folder,omitempty"`
	SentUIDValidity uint32            `json:"sent_uidvalidity,omitempty"`
	SentUID         uint32            `json:"sent_uid,omitempty"`
	Note            string            `json:"note,omitempty"`
	DraftKept       bool              `json:"draft_kept,omitempty"`
	Attachments     []DraftAttachment `json:"attachments"`
}

type sendInput struct {
	draftFieldsInput
	InReplyTo  string   `json:"in_reply_to"`
	References []string `json:"references"`
}

// recipientsOf lists every envelope recipient once, comparing addresses case-insensitively.
func recipientsOf(to, cc, bcc []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range [][]string{to, cc, bcc} {
		for _, address := range list {
			if key := strings.ToLower(address); !seen[key] {
				seen[key] = true
				out = append(out, address)
			}
		}
	}
	return out
}

// checkSend validates a new message or reply without any network access, reads the attachments, and builds
// the message without a Bcc header.
func (s scope) checkSend(ctx context.Context, resolved *config.Resolved, input sendInput) (*outgoing, error) {
	if !s.allowsSender(s.mailbox) {
		return nil, invalidRequest("the mailbox of this connection is outside its sender targets, so it may not send")
	}
	spec, err := s.messageSpec(ctx, resolved, input.draftFieldsInput)
	if err != nil {
		return nil, err
	}
	switch {
	case input.InReplyTo == "" && len(input.References) > 0:
		return nil, invalidRequest("references needs in_reply_to")
	case input.InReplyTo != "":
		if !validMessageID(input.InReplyTo) {
			return nil, invalidRequest("in_reply_to must be one Message-ID as <id@host>")
		}
		if len(input.References) > maxReferences {
			return nil, invalidRequest("references may hold at most 20 Message-IDs")
		}
		for _, id := range input.References {
			if !validMessageID(id) {
				return nil, invalidRequest("every reference must be a Message-ID as <id@host>")
			}
		}
		spec.inReplyTo, spec.references = input.InReplyTo, input.References
		if len(spec.references) == 0 {
			spec.references = []string{input.InReplyTo}
		}
	}
	id, err := messageID(s.mailbox)
	if err != nil {
		return nil, provider.Fail("send message", "no message ID could be generated")
	}
	spec.id, spec.hideBcc = id, true
	raw, summary, err := spec.build()
	if err != nil {
		return nil, provider.Fail("send message", err.Error())
	}
	return &outgoing{raw: raw, from: s.mailbox, rcpts: recipientsOf(input.To, input.Cc, input.Bcc), messageID: id,
		attachments: summary}, nil
}

func (s *Service) InvokeMessagesSend(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input sendInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("send message", "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	msg, err := bound.checkSend(ctx, resolved, input)
	if err != nil {
		return nil, err
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.SendMessage(ctx, msg)
}

func (s *Service) InvokeDraftsSend(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input refArgumentsInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("send draft", "the validated arguments could not be read")
	}
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	ref, err := bound.checkRef(input)
	if err != nil {
		return nil, err
	}
	if !bound.allowsSender(bound.mailbox) {
		return nil, invalidRequest("the mailbox of this connection is outside its sender targets, so it may not send")
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.SendDraft(ctx, ref)
}

// sentFolder finds the one folder the server marks \Sent, under the same rules as trashFolder. It is
// resolved before anything is sent, so a mailbox without a usable Sent folder never sends.
func (c *Client) sentFolder(conn *session, op string) (string, error) {
	return c.specialFolder(conn, op, imap.MailboxAttrSent, "sent")
}

// SendMessage sends a new message or reply and stores its copy.
func (c *Client) SendMessage(ctx context.Context, msg *outgoing) (*SendResult, error) {
	const op = "send message"
	// The IMAP connection waits through the submission, so its time covers both.
	conn, err := c.connectWithin(ctx, op, msg.timeout()+defaultTimeout)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	sent, err := c.sentFolder(conn, op)
	if err != nil {
		return nil, err
	}
	return c.deliver(ctx, conn, op, sent, msg)
}

// SendDraft sends one draft after checking it and stores the copy. The draft stays in the drafts folder.
func (c *Client) SendDraft(ctx context.Context, ref messageRef) (*SendResult, error) {
	const op = "send draft"
	conn, err := c.connectWithin(ctx, op, transferTimeout+defaultTimeout)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	sent, err := c.sentFolder(conn, op)
	if err != nil {
		return nil, err
	}
	loaded, err := c.openDraft(conn, op, ref)
	if err != nil {
		return nil, err
	}
	if loaded.size > maxSendBytes {
		return nil, invalidRequest("the draft is larger than 25 MiB and cannot be sent")
	}
	var raw []byte
	err = streamPart(conn, op, loaded.uid, nil, nil, func(r io.Reader) error {
		var readErr error
		raw, readErr = io.ReadAll(io.LimitReader(r, maxSendBytes+1))
		if readErr == nil && len(raw) > maxSendBytes {
			readErr = invalidRequest("the draft is larger than 25 MiB and cannot be sent")
		}
		return readErr
	})
	if err != nil {
		return nil, err
	}
	msg, err := c.scope.outgoingFromDraft(raw)
	if err != nil {
		return nil, err
	}
	return c.deliver(ctx, conn, op, sent, msg)
}

// deliver submits the message once and then stores the copy in the Sent folder. The submission is never
// repeated. A copy that cannot be confirmed does not turn the sent message into an error.
func (c *Client) deliver(ctx context.Context, conn *session, op, sent string, msg *outgoing) (*SendResult, error) {
	if err := c.smtpSend(ctx, op, msg, msg.timeout()); err != nil {
		return nil, err
	}
	result := &SendResult{MessageID: msg.messageID, Recipients: len(msg.rcpts), Size: int64(len(msg.raw)),
		Attachments: msg.attachments, DraftKept: msg.draftKept}
	data, err := appendWithFlag(conn, sent, msg.raw, imap.FlagSeen, "", op)
	if err != nil {
		result.Note = copyNote
		return result, nil
	}
	result.CopyStored, result.SentFolder = true, sent
	if data != nil {
		result.SentUID, result.SentUIDValidity = uint32(data.UID), data.UIDValidity
	}
	return result, nil
}
