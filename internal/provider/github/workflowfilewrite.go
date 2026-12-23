package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// The workflow file writes; see the maintainer tools in maintain.go.

var workflowFilesCreate = capability.Descriptor{
	ID:      Provider + ".workflow-files.create",
	Version: 1,
	Title:   "Create a GitHub workflow file",
	Description: "Commit one new workflow file directly below .github/workflows/ of " +
		"a repository a connection allows; fails when the file exists, so a repeated call writes nothing; offered only where " +
		"the connection lists it",
	Tags:                  []string{"github", "actions", "workflows", "files", "create", "maintainer"},
	Risk:                  guardedRisk(capability.EffectCreate, capability.IdempotencyIdempotent, workflowFileSensitivity),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: inputSchema(`"path":`+workflowFileSchema+`,"content":`+workflowTextSchema+`,"message":`+
		commitMessageSchema+`,"branch":`+refSchema+`,"author":`+commitPersonSchema+`,"committer":`+commitPersonSchema,
		"path", "content", "message"),
	OutputSchema: json.RawMessage(workflowFileChangeOutput),
	Arguments: append(slices.Clone(workflowFileChangeArguments),
		capability.Argument{Name: "author", Description: "Author of the commit as {name, email, date}, date in " +
			"RFC 3339 and optional; the committer when omitted"},
		capability.Argument{Name: "committer", Description: "Committer of the commit, same form as author; the " +
			"token's user when omitted"}),
	Fields: workflowFileChangeFields,
	Examples: []capability.Example{{
		Description: "Add a lint workflow",
		Arguments: json.RawMessage(`{"path":".github/workflows/lint.yml","content":"name: Lint\non: [push]\n` +
			`jobs: {}\n","message":"ci: add lint workflow"}`),
	}},
}

var workflowFilesUpdate = capability.Descriptor{
	ID:      Provider + ".workflow-files.update",
	Version: 1,
	Title:   "Update a GitHub workflow file",
	Description: "Replace the content of one workflow file directly below .github/workflows/ of " +
		"a repository a connection allows, only while its blob SHA is still the given one, so a changed file is never " +
		"overwritten and a repeated call writes nothing; offered only where the connection lists it",
	Tags:                  []string{"github", "actions", "workflows", "files", "update", "maintainer"},
	Risk:                  guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, workflowFileSensitivity),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: inputSchema(`"path":`+workflowFileSchema+`,"sha":`+blobSHASchema+`,"content":`+workflowTextSchema+
		`,"message":`+commitMessageSchema+`,"branch":`+refSchema, "path", "sha", "content", "message"),
	OutputSchema: json.RawMessage(workflowFileChangeOutput),
	Arguments: append([]capability.Argument{workflowFileChangeArguments[0],
		{Name: "sha", Description: "Blob SHA of the version to replace, as github.workflow-files.get reports it", Required: true},
	}, workflowFileChangeArguments[1:]...),
	Fields: workflowFileChangeFields,
	Examples: []capability.Example{{
		Description: "Update the CI workflow read before",
		Arguments: json.RawMessage(`{"path":".github/workflows/ci.yml","sha":"3d21ec53a331a6f037a91c368710b99387d012c1",` +
			`"content":"name: CI\non: [push, pull_request]\njobs: {}\n","message":"ci: also run on pull requests"}`),
	}},
}

// checkFileChange applies every bound of a file write before a credential is resolved: the path, the blob
// an update replaces, the content, the commit message, and the branch.
func checkFileChange(update bool) func(*actionsArguments, target) error {
	return func(a *actionsArguments, _ target) error {
		switch {
		case !validWorkflowFile(a.Path):
			return invalidRequest("path must name a .yml or .yaml file directly below .github/workflows/")
		case update && !validBlobSHA(a.SHA):
			return invalidRequest("sha must be the blob SHA of the version to replace, as github.workflow-files.get " +
				"reports it")
		case !update && a.SHA != "":
			return invalidRequest("a new workflow file has no sha; change an existing one with github.workflow-files.update")
		case a.Content == "" || len(a.Content) > maxWorkflowFile:
			return invalidRequest(fmt.Sprintf("content must hold between 1 byte and %d KiB", maxWorkflowFile>>10))
		case strings.TrimSpace(a.Message) == "" || utf8.RuneCountInString(a.Message) > maxCommitMessage:
			return invalidRequest(fmt.Sprintf("message must hold between 1 and %d characters", maxCommitMessage))
		case a.Branch != "" && !validRef(a.Branch):
			return invalidRequest("branch must be a branch name")
		}
		if err := checkText("content", a.Content); err != nil {
			return err
		}
		return checkText("message", a.Message)
	}
}

// invokeWorkflowFileCreate is actionsHandler for the one workflow file tool that also names the commit's
// author and committer.
func invokeWorkflowFileCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var arguments struct {
		actionsArguments
		commitPeople
	}
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, unreadable(workflowFilesCreate.ID)
	}
	bound, err := selectTarget(resolved, kindRepository, raw)
	if err != nil {
		return nil, err
	}
	if err := checkFileChange(false)(&arguments.actionsArguments, bound); err != nil {
		return nil, err
	}
	if err := arguments.commitPeople.check(); err != nil {
		return nil, err
	}
	client, err := openAt(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return bound.locate(client.writeWorkflowFile(ctx, &arguments.actionsArguments, arguments.commitPeople))
}

// WorkflowFileChange describes a written workflow file without its content.
type WorkflowFileChange struct {
	Path        string `json:"path"`
	Branch      string `json:"branch,omitempty"`
	PreviousSHA string `json:"previous_sha,omitempty"`
	SHA         string `json:"sha"`
	Size        int    `json:"size"`
	CommitSHA   string `json:"commit_sha"`
	CommitURL   string `json:"commit_url,omitempty"`
}

// writeWorkflowFile creates or, with the blob SHA it replaces, updates one workflow file in one request that
// is never repeated. GitHub refuses a create of an existing file and an update whose blob SHA is no longer
// the file's, so neither can overwrite a version the caller has not seen.
func (c *Client) writeWorkflowFile(ctx context.Context, a *actionsArguments,
	people commitPeople) (*WorkflowFileChange, error) {
	op := "create workflow file"
	body := map[string]any{"message": a.Message, "content": base64.StdEncoding.EncodeToString([]byte(a.Content))}
	if a.SHA != "" {
		op = "update workflow file"
		body["sha"] = a.SHA
	}
	if a.Branch != "" {
		body["branch"] = a.Branch
	}
	people.addTo(body)
	var answer struct {
		Content struct {
			Path string `json:"path"`
			SHA  string `json:"sha"`
			Size int    `json:"size"`
		} `json:"content"`
		Commit struct {
			SHA     string `json:"sha"`
			HTMLURL string `json:"html_url"`
		} `json:"commit"`
	}
	if err := c.restChange(ctx, op, http.MethodPut, c.contentsPath(a.Path, nil), body, &answer); err != nil {
		return nil, people.scrub(fileWriteFailure(err, c.target, a.SHA != ""))
	}
	if answer.Content.Path != a.Path || answer.Content.SHA == "" || answer.Commit.SHA == "" {
		return nil, invalidResponse(op, true)
	}
	return &WorkflowFileChange{Path: answer.Content.Path, Branch: a.Branch, PreviousSHA: a.SHA,
		SHA: answer.Content.SHA, Size: answer.Content.Size, CommitSHA: answer.Commit.SHA,
		CommitURL: answer.Commit.HTMLURL}, nil
}

// fileWriteFailure names what a refused file write most likely means. GitHub answers a stale blob SHA with a
// conflict and a create of an existing file, or an update with an unknown blob, as an invalid request.
func fileWriteFailure(err error, repository target, update bool) error {
	var failure *provider.Error
	if !errors.As(err, &failure) {
		return err
	}
	refused := *failure
	switch {
	case failure.Class == provider.ClassPermission:
		refused.Message = workflowFileChangePermission
	case failure.Message == conflictMessage && update:
		refused.Message = "the workflow file no longer has the given blob SHA, so nothing was written; read it " +
			"again with github.workflow-files.get and apply the change to its current content"
	case failure.Message == conflictMessage:
		refused.Message = "GitHub refused to create the workflow file in the current state of the branch, so " +
			"nothing was written"
	case failure.Message == rejectedMessage && update:
		refused.Message = "GitHub rejected the update, so nothing was written; the blob SHA may not be the " +
			"file's current one on this branch, read it again with github.workflow-files.get"
	case failure.Message == rejectedMessage:
		refused.Message = "GitHub rejected the new file, so nothing was written; a file may already exist at " +
			"this path, read it with github.workflow-files.get and change it with github.workflow-files.update"
	case failure.Class == provider.ClassNotFound:
		refused.Message = "GitHub does not hold " + subject{in: repository}.String() + " or this branch, or does " +
			"not show them to this token; a workflow file change also needs workflow on a classic token or " +
			"Workflows: read and write on a fine-grained one"
	default:
		return err
	}
	return &refused
}
