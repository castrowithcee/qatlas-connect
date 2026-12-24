package localfile

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// A call that runs in another process than its caller leaves its local files to the caller: Remote is the opener of
// such a call and Server the side of the caller. Remote sends a fileRequest and gets a fileAnswer, each with up to
// MaxPiece bytes of a file. Every check of a path, a file and its content happens in the Server, with the types of
// this package. Neither side takes the word of the other one for more than it must: the Server opens only what its
// own call may use, and Remote checks what it is told against what it asked for.

// MaxPiece is how much of a file goes with one request or answer at most.
const MaxPiece = 192 << 10

// The operations of a fileRequest.
const (
	opOpen     = "open"
	opCreate   = "create"
	opRead     = "read"
	opWrite    = "write"
	opSize     = "expect-size"
	opChecksum = "expect-sha256"
	opCommit   = "commit"
	opClose    = "close" // an upload, or a download without a commit
)

// fileRequest asks for one operation. File is the number Remote gave the file when it opened it.
type fileRequest struct {
	Op   string `json:"op"`
	File int64  `json:"file"`
	// Path and Dirs are the file to open and the directories the connection releases, and Range and MaxLength
	// select a part of an upload.
	Path      string   `json:"path,omitempty"`
	Dirs      []string `json:"dirs,omitempty"`
	Range     *Range   `json:"range,omitempty"`
	MaxLength int64    `json:"max_length,omitempty"`
	// Size is the most bytes to read, or the size to expect, and SHA256 the checksum to expect.
	Size   int64  `json:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

type fileAnswer struct {
	// Size is the size of an upload that was opened.
	Size int64 `json:"size,omitempty"`
	// End is set at the end of an upload. SHA256 is then its checksum, or that of a finished download.
	End    bool   `json:"end,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	// Replaced is set where a finished download replaced a file.
	Replaced bool      `json:"replaced,omitempty"`
	Error    *fileFail `json:"error,omitempty"`
}

// fileFail is an error of this package as it goes to the other process.
type fileFail struct {
	Kind string `json:"kind"`
	// Text is the reason of an error that has its own type, and the message of any other one.
	Text string `json:"text,omitempty"`
}

const (
	failPath      = "path"
	failRange     = "range"
	failIntegrity = "integrity"
	failOther     = "other"
	// maxFailText bounds the text of an error, which the system words.
	maxFailText = 1 << 10
)

// failSentinels are the errors a provider or the core recognizes by identity.
var failSentinels = map[string]error{
	"canceled":           context.Canceled,
	"deadline":           context.DeadlineExceeded,
	"needs-confirmation": ErrOverwriteNeedsConfirmation,
	"no-opener":          ErrNoOpener,
	"permission":         fs.ErrPermission,
	"not-exist":          fs.ErrNotExist,
	"exist":              fs.ErrExist,
}

func failOf(err error) *fileFail {
	var pathErr *PathError
	var rangeErr *RangeError
	var integrityErr *IntegrityError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &pathErr):
		return &fileFail{Kind: failPath, Text: pathErr.Reason}
	case errors.As(err, &rangeErr):
		return &fileFail{Kind: failRange, Text: rangeErr.Reason}
	case errors.As(err, &integrityErr):
		return &fileFail{Kind: failIntegrity, Text: integrityErr.Reason}
	}
	text := err.Error()
	text = text[:min(len(text), maxFailText)]
	for kind, sentinel := range failSentinels {
		if errors.Is(err, sentinel) {
			return &fileFail{Kind: kind, Text: text}
		}
	}
	return &fileFail{Kind: failOther, Text: text}
}

// error is the reverse of failOf for a file of direction.
func (f *fileFail) error(direction config.LocalFiles) error {
	switch f.Kind {
	case failPath:
		return pathError(direction, f.Text)
	case failRange:
		return &RangeError{Reason: f.Text}
	case failIntegrity:
		return &IntegrityError{Reason: f.Text}
	}
	sentinel := failSentinels[f.Kind]
	if sentinel != nil && sentinel.Error() == f.Text {
		return sentinel
	}
	return &remoteError{text: f.Text, is: sentinel}
}

// remoteError is a failure of a file operation in the process of the caller.
type remoteError struct {
	text string
	is   error
}

func (e *remoteError) Error() string { return e.text }
func (e *remoteError) Unwrap() error { return e.is }

// isSHA256 reports whether sum is a checksum in the form this package writes it.
func isSHA256(sum string) bool {
	decoded, err := hex.DecodeString(sum)
	return err == nil && len(decoded) == sha256.Size && hex.EncodeToString(decoded) == sum
}

func encodeMessage(message any) []byte {
	// The messages hold strings and numbers, so encoding them cannot fail.
	data, _ := json.Marshal(message)
	return data
}
