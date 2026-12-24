package cli

import "github.com/castrowithcee/qatlas-connect/internal/vaultproc"

// vaultServePrepared reports that PrepareVaultServe succeeded; 'vault serve' does not run without.
var vaultServePrepared bool

// PrepareVaultServe hardens the process of 'qconnect vault serve' and gives it its fixed environment (see
// vaultproc.Prepare). It does nothing for any other command line. The program calls it before Run, so that
// the process is protected before it builds the tool registry and nothing of the run reads a variable of
// whoever started it.
func PrepareVaultServe(args []string) error {
	if len(args) < 2 || args[0] != "vault" || args[1] != "serve" {
		return nil
	}
	if err := vaultproc.Prepare(); err != nil {
		return err
	}
	vaultServePrepared = true
	return nil
}
