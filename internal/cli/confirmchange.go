package cli

import (
	"errors"

	kitcli "github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
)

// askGate checks a request at the gate of its command, which asks its question at the terminal. It is a
// variable only so a test can answer without a real terminal.
var askGate = func(gate *cobracli.Gate, req cobracli.Request) error {
	return gate.Run(req, func() error { return nil })
}

// confirmChange reports whether a person agreed to a change of data. At a terminal the one question is
// enough. In agent mode and without a terminal nobody can answer it, so the change needs --yes and --confirm.
// It is false without an error where the answer is no. The caller has checked the admin rights and the request
// before.
func confirmChange(gate *cobracli.Gate, question string) (bool, error) {
	err := askGate(gate, cobracli.Request{Question: question, Changes: true})
	var failure *kitcli.Failure
	if errors.As(err, &failure) && failure.Code == output.CodeConfirmationDeclined {
		return false, nil
	}
	return err == nil, err
}
