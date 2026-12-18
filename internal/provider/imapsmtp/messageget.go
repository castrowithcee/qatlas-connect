package imapsmtp

import (
	"context"
	"encoding/json"
	"io"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// MessageContent is one message with its bounded text and its attachment metadata.
type MessageContent struct {
	Folder      string `json:"folder"`
	UIDValidity uint32 `json:"uidvalidity"`
	Message
	Body                 string       `json:"body"`
	BodyType             string       `json:"body_type,omitempty"`
	BodyTruncated        bool         `json:"body_truncated"`
	Attachments          []Attachment `json:"attachments"`
	AttachmentCount      int          `json:"attachment_count"`
	AttachmentsTruncated bool         `json:"attachments_truncated"`
}

type refArgumentsInput struct {
	Folder      string `json:"folder"`
	UID         uint32 `json:"uid"`
	UIDValidity uint32 `json:"uidvalidity"`
}

// checkRef validates one message reference against the connection's scope without any network access.
func (s scope) checkRef(input refArgumentsInput) (messageRef, error) {
	if !validFolderName(input.Folder) {
		return messageRef{}, invalidRequest("folder must be one literal folder name, without wildcards or control characters")
	}
	if !s.allowsFolder(input.Folder) {
		return messageRef{}, invalidRequest("folder is outside the targets of this connection")
	}
	if input.UID == 0 || input.UIDValidity == 0 {
		return messageRef{}, invalidRequest("uid and uidvalidity are required")
	}
	return messageRef{folder: normalizeFolder(input.Folder), uid: input.UID, uidValidity: input.UIDValidity}, nil
}

func (s *Service) InvokeMessagesGet(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input refArgumentsInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("get message", "the validated arguments could not be read")
	}
	// Every refusal below happens before a secret is resolved and before any connection is opened.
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
	return client.GetMessage(ctx, ref)
}

// GetMessage opens the folder read-only, reads the message's envelope and structure, and fetches the chosen
// text part with BODY.PEEK and a byte range. The caller has already checked the reference against the scope.
func (c *Client) GetMessage(ctx context.Context, ref messageRef) (*MessageContent, error) {
	const op = "get message"
	conn, err := c.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	if err := examine(conn, op, ref); err != nil {
		return nil, err
	}
	loaded, err := c.load(conn, op, ref)
	if err != nil {
		return nil, err
	}
	result := &MessageContent{
		Folder: ref.folder, UIDValidity: ref.uidValidity,
		Message:     messageOf(loaded.uid, loaded.envelope, loaded.flags, loaded.size, loaded.internalDate),
		Attachments: []Attachment{},
	}
	parts := partsOf(loaded.structure)
	body := bodyPartOf(parts)
	files := attachmentsOf(parts, body)
	result.AttachmentCount = len(files)
	for i, file := range files {
		if i >= MaxAttachments {
			result.AttachmentsTruncated = true
			break
		}
		result.Attachments = append(result.Attachments, attachmentOf(file))
	}
	if body == nil {
		return result, nil
	}
	var raw []byte
	err = streamPart(conn, op, loaded.uid, body.path, &imap.SectionPartial{Offset: 0, Size: maxBodyFetch},
		func(r io.Reader) (err error) {
			raw, err = io.ReadAll(io.LimitReader(r, maxBodyFetch))
			if err != nil {
				return c.service.failure(op, err)
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	result.BodyType = body.mediaType()
	result.Body, result.BodyTruncated = textOf(raw, *body, int64(body.single.Size) > int64(len(raw)))
	return result, nil
}
