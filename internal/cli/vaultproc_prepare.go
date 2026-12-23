package cli

import (
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// vaultServePlaceNamed reports whether the environment 'vault serve' was started with named an explicit
// place of the configuration; PrepareVaultServe removes the variables that do.
var vaultServePlaceNamed bool

// vaultServePrepared reports that PrepareVaultServe fixed the environment; 'vault serve' does not run without.
var vaultServePrepared bool

// PrepareVaultServe gives the process of 'qconnect vault serve' its fixed environment (see
// vaultproc.FixEnvironment) and does nothing for any other command line. The program calls it before Run, so
// that nothing of the run reads a variable of whoever started the process.
func PrepareVaultServe(args []string) error {
	if len(args) < 2 || args[0] != "vault" || args[1] != "serve" {
		return nil
	}
	vaultServePlaceNamed = config.PlaceNamed()
	if err := vaultproc.FixEnvironment(); err != nil {
		return err
	}
	vaultServePrepared = true
	return nil
}
