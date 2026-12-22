package application

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// ForwardCheck reports, without reading a secret, why the connection cannot read the forward credential now,
// as the error its invoke would end with, or nil when it can.
type ForwardCheck func(*config.Resolved, secret.ForwardRef) error

// SetForwardCheck gives discovery its check of the released forward credentials. A core built without a
// resolver needs it, or it names none of them unusable.
func (c *Core) SetForwardCheck(check ForwardCheck) { c.forwardCheck = check }

func (c *Core) forwardUsable(resolved *config.Resolved, ref secret.ForwardRef) error {
	switch {
	case c.forwardCheck != nil:
		return c.forwardCheck(resolved, ref)
	case c.secrets != nil:
		return c.secrets.UsableForwarded(context.Background(), resolved, ref)
	}
	return nil
}
