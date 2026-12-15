package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// writeImportEntryNotes writes what a person should know about one entry of an import, below its line.
func writeImportEntryNotes(out io.Writer, opts *Options, e manage.ImportEntry) {
	if len(e.UsesTarget) > 0 {
		fmt.Fprintf(out, "           uses this installation's %s\n", redactAll(opts.Redactor, e.UsesTarget))
	}
	if len(e.UsedBy) > 0 {
		fmt.Fprintf(out, "           changes connections of this installation: %s\n", redactAll(opts.Redactor, e.UsedBy))
	}
	if len(e.Access) > 0 {
		fmt.Fprintf(out, "           brings local access from the file: %s\n", strings.Join(e.Access, ", "))
	}
	for _, text := range faultTexts(e.Faults) {
		fmt.Fprintf(out, "           faulty, locked until corrected: %s\n", opts.Redactor.Apply(text))
	}
}

// writeImportLocked names the imported connections that a fault locks.
func writeImportLocked(out io.Writer, opts *Options, res manage.ImportResult) {
	if locked := res.Locked(); len(locked) > 0 {
		fmt.Fprintf(out, "faulty, locked until corrected in 'qconnect tui': %s\n", redactAll(opts.Redactor, locked))
	}
}

func faultTexts(problems []config.Problem) []string {
	texts := make([]string, len(problems))
	for i, p := range problems {
		texts[i] = config.FaultText([]config.Problem{p})
	}
	return texts
}
