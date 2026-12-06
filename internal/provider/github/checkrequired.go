package github

import (
	"context"
	"net/url"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// The wait for checks also expects the checks that the rulesets of the target branch require, so a pipeline
// that starts late, or a faster check that is not required, cannot end the wait with none or pass. Only
// rulesets count: the classic branch protection needs an administrator to read. Names are matched as
// reported, never by integration, and they are untrusted data.

// requiredChecksMaxPages bounds the pages of rules read; shortcut: a branch with more than 1000 rules gets
// the contexts of the first ones, when that matters read further.
const requiredChecksMaxPages = 10

// requiredChecks reads the contexts of the required_status_checks rules that apply to branch, once. A read
// that fails, for lack of a right or of the branch, or by rate limit, yields no contexts so the wait behaves
// as without rules; only an ended context is an error.
func (c *Client) requiredChecks(ctx context.Context, branch string) ([]string, error) {
	if branch == "" {
		return nil, nil
	}
	var rules []BranchRule
	for page := 1; page <= requiredChecksMaxPages; page++ {
		read, err := c.getBranchRules(ctx, &branchRulesOptions{Branch: branch, page: page, perPage: 100})
		if err != nil {
			return nil, endedContext(ctx)
		}
		rules = append(rules, read.Rules...)
		if !read.HasMore {
			break
		}
	}
	return requiredContexts(rules), nil
}

// requiredChecksOfRef is requiredChecks for a ref that names a branch of the repository. A tag or a commit
// SHA has no target branch, so it gets no contexts.
func (c *Client) requiredChecksOfRef(ctx context.Context, ref string) ([]string, error) {
	var branch struct{}
	if err := c.rest(ctx, commitChecksOp, c.repoPath("branches/"+url.PathEscape(ref)), &branch); err != nil {
		return nil, endedContext(ctx)
	}
	return c.requiredChecks(ctx, ref)
}

// endedContext is the error of a call whose context ended, and nil while it still runs.
func endedContext(ctx context.Context) error {
	if ctx.Err() == nil {
		return nil
	}
	return provider.Waited("read required checks", "GitHub", ctx.Err())
}

// requiredContexts lists the contexts of the required_status_checks rules once each.
func requiredContexts(rules []BranchRule) []string {
	var names []string
	for _, rule := range rules {
		if rule.Type != "required_status_checks" {
			continue
		}
		parameters, _ := rule.Parameters.(map[string]any)
		entries, _ := parameters["required_status_checks"].([]any)
		for _, entry := range entries {
			item, _ := entry.(map[string]any)
			if name, _ := item["context"].(string); name != "" && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}
