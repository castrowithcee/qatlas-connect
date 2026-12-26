package cli

import (
	"errors"
	"strconv"
	"strings"
	"unicode"

	kitcli "github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
)

// askGate checks a request at the gate of its command, which asks its question at the terminal. It is a
// variable only so a test can answer without a real terminal.
var askGate = func(gate *cobracli.Gate, req cobracli.Request) error {
	return gate.Run(req, func() error { return nil })
}

// escapeQuestion shows every unprintable character but a line break as a Go escape, since the gate writes its
// question as it is: a name or path from the command line must not redraw what the person answers.
func escapeQuestion(question string) string {
	var b strings.Builder
	for _, r := range question {
		if r == '\n' || unicode.IsPrint(r) {
			b.WriteRune(r)
			continue
		}
		quoted := strconv.QuoteRune(r)
		b.WriteString(quoted[1 : len(quoted)-1])
	}
	return b.String()
}

// confirmChange reports whether a person agreed to a change of data. At a terminal the one question is
// enough. In agent mode and without a terminal nobody can answer it, so the change needs --yes and --confirm;
// --yes at a terminal leaves nothing to ask and needs --confirm too. It is false without an error where the
// answer is no. The caller has checked the admin rights and the request before.
func confirmChange(opts *Options, gate *cobracli.Gate, yes bool, question string) (bool, error) {
	err := askGate(gate, cobracli.Request{Question: escapeQuestion(question), Changes: yes || opts.Agent || !checkInteractive()})
	var failure *kitcli.Failure
	if errors.As(err, &failure) && failure.Code == output.CodeConfirmationDeclined {
		return false, nil
	}
	return err == nil, err
}
