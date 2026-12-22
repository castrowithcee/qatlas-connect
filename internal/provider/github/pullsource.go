package github

import "strings"

// validHead mirrors headPattern: a branch name, or LOGIN:branch for a fork.
func validHead(value string) bool {
	login, branch, ok := strings.Cut(value, ":")
	if !ok {
		return validRef(value)
	}
	return validLogin(login) && validRef(branch)
}

// checkPullSource checks the source of a new pull request. A fork is admitted like a side of a comparison
// (checkCompareSide): by its owner, under the bound repository's name. The refusal never quotes the owner.
func checkPullSource(head string, bound target, allowed allowlist) error {
	if head == "" || !validHead(head) {
		return invalidRequest("head must be a branch, or LOGIN:branch for a fork")
	}
	owner, _, forked := strings.Cut(head, ":")
	if forked && !allowed.admitsRepository(target{kind: kindRepository, owner: owner, repo: bound.repo}) {
		return invalidRequest("head names a fork that is not available on this connection; use a branch of the " +
			"repository itself")
	}
	return nil
}
