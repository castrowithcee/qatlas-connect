package github

import "context"

// ownDestinationAllowed refuses, before a credential is resolved, to make a repository under the account behind
// the token on a connection whose targets name no user. Which account it is, only GitHub knows: refuseOwnAccount
// checks it. Unlike accountWideAllowed it accepts repository targets beside the user, since a fork needs its
// source among them.
func ownDestinationAllowed(allowed allowlist) error {
	if allowed.bound() && !allowed.namesUser("") {
		return invalidRequest("the targets of this connection name no user, so it may not make a repository under " +
			"the account behind its token; pass an organization its targets name as orgs/LOGIN, or add the token's " +
			"account as users/LOGIN to the targets")
	}
	return nil
}

// refuseOwnAccount refuses to make the repository name under the account behind the token unless the targets
// name that account and no exclusion covers it or the name. It sends one read, and none while nothing
// restricts the connection.
func (c *Client) refuseOwnAccount(ctx context.Context, name string) error {
	if c.allowed.open() {
		return nil
	}
	account, err := c.getAccount(ctx)
	if err != nil {
		return err
	}
	if c.allowed.bound() && !c.allowed.namesUser(account.Login) {
		return invalidRequest("the account behind this connection's token is not one of the users its targets " +
			"name; add it as users/LOGIN to the targets or pass an organization they name")
	}
	return c.allowed.refuseDestination(account.Login, name)
}
