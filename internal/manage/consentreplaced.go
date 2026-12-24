package manage

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// ReplacedConsentNote is what a surface says about a consent that replaced a stored one. The earlier token is
// not revoked, since at some providers that ends the whole access, the new token included.
const ReplacedConsentNote = "the refresh token of the earlier consent was replaced here but stays valid at the " +
	"provider until it is revoked there"

// replaces reports whether another refresh token than refresh is stored now. One that cannot be read is not
// reported; storing then names the reason itself.
func (c *Consent) replaces(ctx context.Context, refresh string) bool {
	earlier, held, _ := c.svc.storedRole(ctx, c.credential, c.entry, config.RoleRefreshToken)
	return held && earlier != refresh
}
