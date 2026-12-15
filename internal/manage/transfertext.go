package manage

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/configfile"
)

// An export also travels as text, through the clipboard instead of a file. Encrypted, it is age's text form.
// Without secrets it is the YAML of the file, closed by YAML's own end marker: a terminal may cut a long text
// off, and YAML that stops between two entries still reads as a smaller export.

// transferTextEnd closes the text of an export that is not encrypted.
const transferTextEnd = "...\n"

// errUnencryptedText refuses plain secrets as text: a clipboard may be kept, listed or synchronised.
var errUnencryptedText = errors.New("an export with secrets leaves as text only encrypted with an export passphrase")

// exportWriter takes the finished export and completes the result with where it went.
type exportWriter func(data []byte, res *ExportResult) error

// toNewFile writes the export to a new file at path, and is nil for an empty path, which gives the preview.
func toNewFile(path string) exportWriter {
	if path == "" {
		return nil
	}
	return func(data []byte, res *ExportResult) error {
		if err := configfile.WriteNewPrivateFile(path, data); err != nil {
			return err
		}
		res.Path = path
		return nil
	}
}

// ExportConfigText is ExportConfig, or ExportConfigWithSecrets where opts is set, that returns the export as a
// text to copy and writes no file. An import takes it as ImportSource.Text. Secrets leave only encrypted.
func (s *Service) ExportConfigText(sel ExportSelection, opts *SecretExport) (string, *ExportResult, error) {
	if opts != nil && (opts.Unencrypted || opts.ExportPassphrase == nil) {
		return "", nil, errUnencryptedText
	}
	var text string
	res, err := s.export(sel, opts, func(data []byte, res *ExportResult) error {
		if !res.Encrypted {
			text = string(data) + transferTextEnd
			return nil
		}
		armored, err := vault.ArmorExport(data)
		text = string(armored)
		return err
	})
	if err != nil {
		return "", nil, err
	}
	return text, res, nil
}

// ImportSource is what an import reads: the file at Path, or Text where it is set, a pasted export.
type ImportSource struct {
	Path, Text string
}

// name is the source in the texts of an import.
func (src ImportSource) name() string {
	if src.Text != "" {
		return "the pasted text"
	}
	return src.Path
}

// read returns the name and the bytes of the source, bounded. A terminal hands a line break of a paste over as a carriage
// return, and a text that lost its end is refused before anything asks for its passphrase.
func (src ImportSource) read() (name string, data []byte, err error) {
	name = src.name()
	if src.Text == "" {
		data, err = readLimited(src.Path)
		return name, data, err
	}
	if len(src.Text) > maxTransferSize {
		return name, nil, fmt.Errorf("%s is larger than %d MiB", name, maxTransferSize>>20)
	}
	data = []byte(strings.TrimSpace(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(src.Text)) + "\n")
	plain := bytes.HasPrefix(data, []byte("format: "+TransferFormat+"\n"))
	if vault.IsCutOffExport(data) || plain && !bytes.HasSuffix(data, []byte("\n"+transferTextEnd)) {
		return name, nil, fmt.Errorf("%s is incomplete: its end is missing; copy it again or export to a file", name)
	}
	return name, data, nil
}
