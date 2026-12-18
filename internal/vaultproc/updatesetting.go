package vaultproc

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// updateSetting answers the update and keep-unlocked settings from settings.age; an untrusted one reads as
// lock. A process that does not hand over has no update setting to answer.
func (p *process) updateSetting(_ context.Context, held *kitvaultproc.Held, _ json.RawMessage) (any, error) {
	if p.vaultDir == "" {
		return updateResult{}, nil
	}
	settings, err := vault.ReadSettings(p.vaultDir, held.Identity())
	if !p.update {
		return updateResult{KeepUnlocked: settings.KeepUnlocked}, nil
	}
	return updateResult{Update: string(settings.Update), SettingsUntrusted: errors.Is(err, vault.ErrSettingsUntrusted),
		KeepUnlocked: settings.KeepUnlocked}, nil
}
