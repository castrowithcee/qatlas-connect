package imapsmtp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// PartPattern is the form of a part number: dot-separated positive integers, at most maxPartDepth of them.
const PartPattern = `^[1-9][0-9]{0,2}(\.[1-9][0-9]{0,2}){0,` + "7" + `}$`

var partRegexp = regexp.MustCompile(PartPattern)

// AttachmentContent is one attachment. ContentBase64 is empty when the content went to a local file.
type AttachmentContent struct {
	Folder        string `json:"folder"`
	UIDValidity   uint32 `json:"uidvalidity"`
	UID           uint32 `json:"uid"`
	Part          string `json:"part"`
	Name          string `json:"name,omitempty"`
	Type          string `json:"type"`
	Size          int64  `json:"size"`
	SHA256        string `json:"sha256"`
	ContentBase64 string `json:"content_base64,omitempty"`
}

type attachmentArguments struct {
	refArgumentsInput
	Part      string `json:"part"`
	LocalPath string `json:"local_path"`
}

// parsePart reads a part number into the path it names. It only identifies a part of the message's own
// structure; the section that is fetched comes from that structure, never from this value.
func parsePart(value string) ([]int, bool) {
	if !partRegexp.MatchString(value) {
		return nil, false
	}
	fields := strings.Split(value, ".")
	if len(fields) > maxPartDepth {
		return nil, false
	}
	path := make([]int, len(fields))
	for i, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil {
			return nil, false
		}
		path[i] = n
	}
	return path, true
}

func (s *Service) InvokeAttachmentsGet(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "get attachment"
	var input attachmentArguments
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail(op, "the validated arguments could not be read")
	}
	// Every refusal below happens before a secret is resolved and before any connection is opened.
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	ref, err := bound.checkRef(input.refArgumentsInput)
	if err != nil {
		return nil, err
	}
	if _, ok := parsePart(input.Part); !ok {
		return nil, invalidRequest("part must be a part number from messages.get, such as 2 or 1.2")
	}
	var download localfile.DownloadFile
	if input.LocalPath != "" {
		// The local target is prepared before the credential is resolved, so a path outside the release is
		// refused without secret access or provider I/O.
		download, err = localfile.CreateDownload(ctx, resolved, input.LocalPath)
		if err != nil {
			return nil, err
		}
		defer func() { _ = download.Abort() }() // does nothing after a successful Commit
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.GetAttachment(ctx, ref, input.Part, download)
}

// GetAttachment reads one attachment: inline when download is nil, else into download, which it commits.
// The part number must name a part that the message's BODYSTRUCTURE lists as an attachment.
func (c *Client) GetAttachment(ctx context.Context, ref messageRef, part string, download localfile.DownloadFile) (*AttachmentContent, error) {
	const op = "get attachment"
	timeout := defaultTimeout
	if download != nil {
		timeout = transferTimeout
	}
	conn, err := c.connectWithin(ctx, op, timeout)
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
	parts := partsOf(loaded.structure)
	var found *mimePart
	for _, candidate := range attachmentsOf(parts, bodyPartOf(parts)) {
		if candidate.id() == part {
			candidate := candidate
			found = &candidate
			break
		}
	}
	if found == nil {
		return nil, &provider.Error{Class: provider.ClassNotFound, Op: op,
			Message: "the message holds no attachment with this part number"}
	}
	result := &AttachmentContent{
		Folder: ref.folder, UIDValidity: ref.uidValidity, UID: ref.uid, Part: found.id(),
		Name: nameOf(*found), Type: clean(found.mediaType(), maxMediaType),
	}
	if _, ok := decodeReader(found.single.Encoding, strings.NewReader("")); !ok {
		return nil, provider.InvalidResponse(op, "the attachment uses a transfer encoding that is not supported")
	}
	if download == nil {
		if int64(found.single.Size) > maxInlineEncoded {
			return nil, errInlineTooLarge()
		}
		err = c.readInline(conn, op, loaded.uid, *found, result)
	} else {
		err = c.writeFile(conn, op, loaded.uid, *found, result, download)
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}

func errInlineTooLarge() error {
	return invalidRequest("the attachment is larger than 4 MiB; pass local_path to write it to a released local directory")
}

// readInline reads the decoded content into result, at most maxInlineBytes of it.
func (c *Client) readInline(conn *session, op string, uid imap.UID, part mimePart, result *AttachmentContent) error {
	return streamPart(conn, op, uid, part.path, nil, func(r io.Reader) error {
		decoded, _ := decodeReader(part.single.Encoding, io.LimitReader(r, maxInlineEncoded+1))
		content, err := io.ReadAll(io.LimitReader(decoded, maxInlineBytes+1))
		switch {
		case len(content) > maxInlineBytes:
			return errInlineTooLarge()
		case err != nil:
			return c.service.transferFailure(op, err)
		}
		sum := sha256.Sum256(content)
		result.Size = int64(len(content))
		result.SHA256 = hex.EncodeToString(sum[:])
		result.ContentBase64 = base64.StdEncoding.EncodeToString(content)
		return nil
	})
}

// writeFile streams the decoded content into the download and commits it.
func (c *Client) writeFile(conn *session, op string, uid imap.UID, part mimePart, result *AttachmentContent,
	download localfile.DownloadFile) error {
	err := streamPart(conn, op, uid, part.path, nil, func(r io.Reader) error {
		decoded, _ := decodeReader(part.single.Encoding, r)
		if _, err := download.ReadFrom(decoded); err != nil {
			return c.service.transferFailure(op, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := download.Commit(); err != nil {
		return err
	}
	sum, _ := download.SHA256()
	result.Size, result.SHA256 = download.Size(), sum
	return nil
}

// transferFailure reports a failed attachment transfer without any provider text. A local file problem
// keeps its own error, which never names the path.
func (s *Service) transferFailure(op string, err error) error {
	var integrity *localfile.IntegrityError
	var path *localfile.PathError
	var providerErr *provider.Error
	var netErr net.Error
	switch {
	case errors.As(err, &integrity), errors.As(err, &path), errors.As(err, &providerErr):
		return err
	case errors.Is(err, localfile.ErrOverwriteNeedsConfirmation):
		return err
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled), errors.As(err, &netErr):
		return provider.Transport(op, s.Name, err)
	}
	return provider.InvalidResponse(op, "the attachment could not be read completely or is not correctly encoded")
}
