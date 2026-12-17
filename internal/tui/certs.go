package tui

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/projectpath"
)

// certsLabel is the row of a service form that holds the CA certificates of the service.
const certsLabel = "certificates"

// certsField is the row of a service's CA certificates, holding their PEM text.
func certsField(pem string) field {
	f := field{label: certsLabel, kind: fieldCerts, pem: pem}
	return f.withHint(tr(tFormCertsHint)).withDetail(tr(tFormCertsDetail))
}

// certsText is the PEM text of the certificates row of the open service form.
func (m *Model) certsText() string {
	if f := m.field(certsLabel); f != nil {
		return f.pem
	}
	return ""
}

// certsCount is how many certificates the text holds, or that it is unreadable; "" for none.
func certsCount(pem string) string {
	if strings.TrimSpace(pem) == "" {
		return ""
	}
	certs, err := config.DescribeCACertificates(pem)
	if err != nil {
		return tr(tFormCertsUnreadable)
	}
	return tr(tFormCertsCount, len(certs))
}

// certsSummary is the one-line value of the row.
func certsSummary(pem string) string {
	if count := certsCount(pem); count != "" {
		return count
	}
	return emptyValue(wordNone)
}

// certsDetail lists each certificate with subject, issuer, expiry and SHA-256, one per line.
func certsDetail(pem string) string {
	certs, err := config.DescribeCACertificates(pem)
	if err != nil {
		return ""
	}
	lines := make([]string, len(certs))
	for i, c := range certs {
		lines[i] = tr(tFormCertsEntry, c.Subject, c.Issuer, c.NotAfter.UTC().Format("2006-01-02"), c.SHA256)
	}
	return "\n" + strings.Join(lines, "\n")
}

// certsRowKey runs enter and delete on the certificates row: enter opens the dialog, delete drops the
// certificates from the form (saved with it).
func (m *Model) certsRowKey(key tea.KeyPressMsg) tea.Cmd {
	switch {
	case keyIs(key, actEnter):
		m.dropQuestion()
		m.certsDraft = ""
		m.screen = screenCerts
		m.clearMessages()
	case keyIs(key, actDelete):
		if f := m.field(certsLabel); f != nil && f.pem != "" {
			f.pem = ""
			m.status = tr(tFormCertsRemoved)
		}
	}
	return nil
}

// certsAsk is the dialog that takes pasted PEM text or the path of a file that holds it.
func (m *Model) certsAsk() ask {
	return ask{title: tFormCertsTitle, question: tr(tFormCertsQuestion), consequence: tr(tFormCertsConsequence),
		input: true, value: m.certsDraft, suggest: projectpath.Files, saveEnters: true, keep: actEnter,
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} set")},
			{Action: actSave, Label: hintLabelID("{enter} set")},
			{Action: actBack, Label: hintLabelID("{back} cancel")}}}
}

// answerCerts checks the typed certificates and puts them into the row; they take effect when the form is saved
// and the connections of the service are approved.
func (m *Model) answerCerts(act action) tea.Cmd {
	switch act {
	case actBack:
		m.screen = screenForm
		m.certsDraft = ""
		m.status = tr(tCancelled)
	case actEnter, actSave:
		typed := strings.TrimSpace(m.question.Value())
		if typed == "" {
			m.fail = tr(tFormCertsNothingTyped)
			return nil
		}
		pem, err := certsFromInput(typed)
		if err != nil {
			m.fail = tr(tFormCertsInvalid, err)
			return nil
		}
		m.takeInput()
		m.certsDraft = ""
		m.field(certsLabel).pem = pem
		m.screen = screenForm
		m.fail = ""
		m.status = tr(tFormCertsSet)
	}
	return nil
}

// certsFromInput reads the PEM text of typed, which is the path of a file unless it starts a PEM block. A text
// pasted into a single line holds spaces where its line breaks were, which this restores. Errors never echo
// the text.
func certsFromInput(typed string) (string, error) {
	text := typed
	if strings.HasPrefix(typed, "-----BEGIN") {
		text = pemFromLine(typed)
	} else {
		data, err := readLimited(absolutePath(typed))
		if err != nil {
			return "", err
		}
		text = string(data)
	}
	if _, err := config.ParseCACertificates(text); err != nil {
		return "", err
	}
	return strings.TrimSpace(text) + "\n", nil
}

// pemEdge matches a PEM boundary line whose words were split by pemFromLine.
var pemEdge = regexp.MustCompile(`-----(?:BEGIN|END)(?:\n[A-Z]+)+-----`)

// pemFromLine puts back the line breaks of PEM text that was pasted into a single line.
func pemFromLine(line string) string {
	text := strings.Join(strings.Fields(line), "\n")
	return pemEdge.ReplaceAllStringFunc(text, func(edge string) string { return strings.ReplaceAll(edge, "\n", " ") })
}

// readLimited reads a file of at most config.MaxCACertificatesSize bytes. The error names no content.
func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot be read from the file: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, config.MaxCACertificatesSize+1))
	if err != nil {
		return nil, fmt.Errorf("cannot be read from the file: %w", err)
	}
	return data, nil
}

// valueAsk is the dialog of the screens that take one typed value for a row: a secret or the certificates.
func (m *Model) valueAsk() ask {
	if m.screen == screenCerts {
		return m.certsAsk()
	}
	return m.secretAsk()
}

// answerValue answers the dialog of valueAsk.
func (m *Model) answerValue(act action) tea.Cmd {
	if m.screen == screenCerts {
		return m.answerCerts(act)
	}
	return m.answerSecret(act)
}
