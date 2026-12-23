package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// removePlainCopies lets the management core delete the unencrypted vault copies after a command that set or
// asked for the vault passphrase. What agents read, the output of invoke and mcp, stays as it is.
func removePlainCopies(root *cobra.Command, opts *Options, args []string, stderr io.Writer) {
	if opts.Secrets == nil || opts.Secrets.Vault() == nil {
		return
	}
	path, err := config.Path(opts.Config)
	if err != nil {
		return
	}
	cleanup := manage.ForVault(config.NewStore(path), opts.Secrets.Vault(), connlog.SurfaceCLI,
		opts.Redactor).RemovePlainCopies()
	if c, _, err := root.Find(args); err == nil && (c.Name() == "invoke" || c.Name() == "mcp") {
		return
	}
	printDeletedCopies(stderr, cleanup.Deleted)
	if cleanup.Warning != "" {
		fmt.Fprintln(stderr, withQatlasPrefix(cleanup.Warning))
	}
}

// printVaultCopies names the vault copies a change made and how many older ones it deleted.
func printVaultCopies(w io.Writer, copies []string, deleted int) {
	if len(copies) > 0 {
		fmt.Fprintf(w, "the vault files are backed up as %s\n", strings.Join(copies, ", "))
	}
	printDeletedCopies(w, deleted)
}

func printDeletedCopies(w io.Writer, deleted int) {
	if deleted > 0 {
		fmt.Fprintf(w, "old copies of the vault deleted from backups/: %d\n", deleted)
	}
}

// printMigrationCopies names the vault copies of a migration and what became of older ones.
func printMigrationCopies(w io.Writer, m *manage.Migration) {
	if len(m.VaultCopies) > 0 {
		fmt.Fprintf(w, "qconnect: the vault files are backed up as %s\n", strings.Join(m.VaultCopies, ", "))
	}
	if m.Copies.Deleted > 0 {
		fmt.Fprint(w, "qconnect: ")
		printDeletedCopies(w, m.Copies.Deleted)
	}
	if m.Copies.Warning != "" {
		fmt.Fprintln(w, withQatlasPrefix(m.Copies.Warning))
	}
}
