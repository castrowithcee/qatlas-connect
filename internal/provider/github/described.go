package github

// The entry members whose text the compact contract of describe prints.
var repositoriesListDescribed = []string{
	"description", "url", "created_at", "updated_at", "pushed_at", "is_fork", "is_template",
	"primary_language", "stargazer_count", "fork_count", "default_branch_ref", "viewer_permission",
	"issues_total_count", "pull_requests_total_count",
}

var repositoriesSearchDescribed = []string{
	"homepage", "default_branch", "open_issues_count", "topics", "license", "created_at", "pushed_at",
	"score",
}

var issuesListDescribed = []string{
	"id", "author", "url", "body", "body_truncated", "created_at", "closed_at", "state_reason", "milestone",
	"parent", "sub_issues_summary", "comments_total_count",
}

var issuesSearchDescribed = []string{
	"draft", "user", "body", "body_truncated", "created_at", "closed_at", "state_reason", "issue_type",
	"milestone_detail", "comments",
}

var pullRequestsSearchDescribed = []string{
	"merged_at", "user", "body", "body_truncated", "created_at", "closed_at", "state_reason",
	"milestone_detail", "comments",
}

var itemsListDescribed = []string{
	"url", "updated_at", "content", "field_values", "field_values_truncated",
}

var issueEventsDescribed = []string{
	"id", "event", "actor", "created_at", "label", "assignee", "milestone", "rename", "commit_id", "issue",
}

var issueTimelineDescribed = []string{
	"id", "event", "actor", "created_at", "label", "assignee", "rename", "body", "body_truncated", "user",
	"state", "source", "sha", "message", "submitted_at", "url",
}
