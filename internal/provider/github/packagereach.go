package github

import (
	"context"
	"strings"
)

const packageOutOfReach = "this package is not available for changes on this connection; nothing was changed"

// packageUnlinked refuses an answer without a repository: it does not tell a package without one from one linked to
// a repository the credential cannot read.
const packageUnlinked = "GitHub names no repository for this package, so this connection, whose targets limit the " +
	"repositories, cannot tell whether the package is within them; nothing was changed"

// packageChange guards a package change: where the connection limits the repositories of the owner, the package
// is read once first, and a failed read sends no change.
func packageChange[T any](change func(*Client, context.Context, *packagesArguments) (T, error),
) func(context.Context, *Client, *packagesArguments) (any, error) {
	return func(ctx context.Context, c *Client, a *packagesArguments) (any, error) {
		if err := c.checkPackageReach(ctx, a); err != nil {
			return nil, err
		}
		return change(c, ctx, a)
	}
}

func (c *Client) checkPackageReach(ctx context.Context, a *packagesArguments) error {
	const op = "read package before change"
	if !c.allowed.restrictsRepositories(c.target.owner) {
		return nil
	}
	var raw packageRaw
	if err := c.rest(ctx, op, c.packagePath(a.PackageType, a.PackageName), &raw); err != nil {
		return actionsFailure(err, packagesReadPermission)
	}
	if _, ok := raw.project(c.allowed); !ok {
		return invalidEntry(op, "a package")
	}
	if raw.Repository == nil {
		return invalidRequest(packageUnlinked)
	}
	if !c.allowed.reachesLinked(c.target.owner, filled(raw.Repository.FullName)) {
		return invalidRequest(packageOutOfReach)
	}
	return nil
}

// reachesLinked reports whether a repository linked to something of one owner may be changed with it: it is not
// excluded, and it is a target itself or belongs to the owner while no target narrows that owner to single
// repositories. A repository without a readable name is out of reach.
func (a allowlist) reachesLinked(login string, fullName *string) bool {
	if fullName == nil {
		return false
	}
	owner, name, ok := strings.Cut(*fullName, "/")
	if !ok || owner == "" || name == "" {
		return false
	}
	repository := target{kind: kindRepository, owner: owner, repo: name}
	if a.excluded(repository) {
		return false
	}
	return a.allows(repository) ||
		strings.EqualFold(owner, login) && !(allowlist{targets: a.targets}).restrictsRepositories(login)
}
