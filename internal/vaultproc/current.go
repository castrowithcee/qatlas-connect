package vaultproc

import (
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// readContents reads the vault on disk; a test counts the reads.
var readContents = vault.ReadContents

// followed is what the process knows of the vault on disk beside the held document.
type followed struct {
	// state is the state of the vault's files the held document was read from; nil while the document held is
	// not known to be theirs, at the start and after a read that failed.
	state *vault.FilesState
	names vault.Names
	// earlier are the approvals held since the unlock of a vault that has no approvals.age yet; begun is set
	// once they were taken from the document the process started with. See vault.ReadContents.
	earlier map[string]string
	begun   bool
}

// current decodes what the vault on disk holds now, for a handler that needs secrets or approvals. The caller
// wipes it.
func (p *process) current(held *kitvaultproc.Held) (*document, error) {
	if err := p.follow(held); err != nil {
		return nil, err
	}
	return heldDocument(held)
}

// follow makes the held document what the vault on disk holds now, reading it again only where its files
// changed. A vault that cannot be read or was tampered with ends what was held before: the process then holds
// no secret and answers with an error until a read succeeds.
func (p *process) follow(held *kitvaultproc.Held) error {
	state, err := vault.FilesStateOf(p.vaultDir)
	if err == nil && p.vault.state != nil && *p.vault.state == state {
		return nil
	}
	if !p.vault.begun {
		if d, err := heldDocument(held); err == nil {
			p.vault.earlier, p.vault.begun = d.Bindings.Approvals, true
			d.wipe()
		}
	}
	p.vault.state, p.vault.names = nil, vault.Names{}
	if err == nil {
		err = p.reread(held)
	}
	if err == nil {
		return nil
	}
	// The approvals kept are only ever compared with the document on disk; they release nothing by themselves.
	dropped := documentOf(nil, vault.Bindings{Approvals: p.vault.earlier})
	if err := replace(held, dropped); err != nil {
		return err
	}
	if errors.Is(err, vault.ErrApprovalsTampered) {
		return &kitvaultproc.Error{Code: codeApprovalsTampered}
	}
	return &kitvaultproc.Error{Code: codeUnreadable}
}

// reread replaces the held document, which overwrites the values it held, with the vault on disk.
func (p *process) reread(held *kitvaultproc.Held) error {
	contents, state, err := readContents(p.vaultDir, held.Identity(), p.vault.earlier)
	if err != nil {
		return err
	}
	d := documentOf(contents.Secrets, contents.Bindings)
	defer d.wipe()
	if err := replace(held, d); err != nil {
		return err
	}
	p.vault.earlier = nil
	if !contents.ApprovalsFile {
		p.vault.earlier = d.Bindings.Approvals
	}
	p.vault.state, p.vault.names = &state, contents.Names
	return nil
}
