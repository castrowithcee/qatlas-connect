package tui

import "github.com/castrowithcee/qatlas-connect/internal/manage"

// openWithMachineKeyFn opens the locked vault with its machine key and starts its vault process, where the
// vault's settings keep it unlocked: manage.Service.OpenWithMachineKey for a real run, which starts a second
// copy of the running program. A test replaces it, as it does startVaultProcessFn.
var openWithMachineKeyFn = (*manage.Service).OpenWithMachineKey
