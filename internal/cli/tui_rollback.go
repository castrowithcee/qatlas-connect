package cli

import (
	"context"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/selfupdate"
)

// rollbackPlan is an older version that was checked against the configuration.
type rollbackPlan struct {
	updater     *lockingUpdater
	replacement *vaultReplacement
	client      *selfupdate.Client
	prepared    *selfupdate.Prepared
	check       *manage.RollbackCheck
}

func (p *rollbackPlan) Reads() bool { return p.check.Reads }

func (p *rollbackPlan) Backup() (string, time.Time, bool) {
	if p.check.Reads || p.check.Offer == nil {
		return "", time.Time{}, false
	}
	return p.check.Offer.Name, p.check.Offer.Time, true
}

// Install installs the older version, restoring the offered backup first when restore is true.
func (p *rollbackPlan) Install(ctx context.Context, restore bool) (selfupdate.Result, error) {
	result, err := p.updater.svc.Rollback(ctx, p.client, p.prepared, p.check, restore)
	p.updater.note = noteWithNotice(p.replacement.finish(), result)
	return result, err
}
