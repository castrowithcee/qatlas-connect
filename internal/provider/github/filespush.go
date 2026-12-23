package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// github.files.push writes several files as one commit through the Git Data API; see the overview of the
// repository writes in contentswrite.go.

// Bounds of github.files.push.
const (
	// maxFilesPushCount bounds how many files one push may write in a single commit: enough for a real change
	// set, small enough that a mistaken call cannot script a large tree rewrite through this tool.
	maxFilesPushCount = 100
	// maxFilesPushBytes bounds the combined content of every file of one push; maxContentsPutBytes already
	// bounds each file on its own, so this is the binding limit for a call with many files.
	maxFilesPushBytes = 4 << 20
)

const filesPushFileSchema = `{"type":"object","properties":{"path":` + contentsPathSchema + `,"content":` +
	workflowTextSchema + `,"mode":{"type":"string","enum":["` + modeFile + `","` + modeExecutable + `","` +
	modeSymlink + `"]}},"required":["path","content"],"additionalProperties":false}`

const filesPushFilesSchema = `{"type":"array","minItems":1,"maxItems":100,"items":` + filesPushFileSchema + `}`

const filesPushOutput = `{"type":"object","properties":{"branch":{"type":"string"},"commit_sha":{"type":"string"},` +
	`"commit_url":{"type":"string"},"parent_sha":{"type":"string"},"paths":{"type":"array","items":` +
	`{"type":"string"}}},"required":["branch","commit_sha","parent_sha","paths"],"additionalProperties":false}`

var filesPush = capability.Descriptor{
	ID:      Provider + ".files.push",
	Version: 1,
	Title:   "Push several GitHub repository files as one commit",
	Description: "Write several files of a repository a connection allows as one commit on an " +
		"existing branch, through the Git Data API: reads the branch's current head and tree, creates a blob " +
		"per file and one new tree, creates one commit with the read head as its only parent, and moves the " +
		"branch to it with a fast-forward-only update, refused with nothing written when the branch moved " +
		"since the read; content is written as UTF-8 text and never below .github/workflows/, which the " +
		"workflow file tools maintain instead; offered only where a connection's tools list names it, since " +
		"several files land in one commit that cannot be undone by halves",
	Tags:                  []string{"github", "files", "contents", "push", "commit"},
	Risk:                  guardedRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent, dataSensitivity),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: inputSchema(`"branch":`+refSchema+`,"message":`+commitMessageSchema+`,"files":`+
		filesPushFilesSchema+`,"expected_head_sha":`+blobSHASchema+`,"author":`+commitPersonSchema+
		`,"committer":`+commitPersonSchema+`,"signature":`+signatureSchema, "branch", "message", "files"),
	OutputSchema: json.RawMessage(filesPushOutput),
	Arguments: []capability.Argument{
		{Name: "branch", Description: "Branch to commit to; refused with nothing written if it moved since " +
			"this call read it", Required: true},
		{Name: "message", Description: "Commit message, at most 1000 characters", Required: true},
		{Name: "files", Description: "Files to write, 1 to 100, each with path (never below " +
			".github/workflows/, no path repeated), content as UTF-8 text, and optionally mode: 100644 file " +
			"(default), 100755 executable, or 120000 symlink whose content is the target path", Required: true},
		{Name: "expected_head_sha", Description: "Commit SHA the branch is expected to be at; when given and " +
			"the branch is at another commit, the call is refused before any blob is created"},
		{Name: "author", Description: "Author of the commit as {name, email, date}, date in RFC 3339 and " +
			"optional; the token's user when omitted"},
		{Name: "committer", Description: "Committer of the commit, same form as author; the author when omitted"},
		{Name: "signature", Description: "ASCII-armored detached PGP signature of this exact commit (tree, " +
			"parent, author, committer with their dates, message); needs author and a date on every given person; " +
			"set expected_head_sha to the signed parent"},
	},
	Fields: []capability.Field{
		{Name: "branch", Description: "Branch the commit was written to"},
		{Name: "commit_sha", Description: "Commit GitHub created for the change"},
		{Name: "commit_url", Description: "URL of the commit GitHub created"},
		{Name: "parent_sha", Description: "Commit SHA the branch was at before this push, the new commit's only parent"},
		{Name: "paths", Description: "Paths written, in the order given"},
	},
	Examples: []capability.Example{{
		Description: "Write two files in one commit",
		Arguments: json.RawMessage(`{"branch":"main","message":"docs: add two pages",` +
			`"files":[{"path":"docs/a.md","content":"# A\n"},{"path":"docs/b.md","content":"# B\n"}]}`),
	}},
}

// filesPushArguments are the arguments of github.files.push.
type filesPushArguments struct {
	Branch          string          `json:"branch"`
	Message         string          `json:"message"`
	Files           []filePushEntry `json:"files"`
	ExpectedHeadSHA string          `json:"expected_head_sha"`
	Signature       string          `json:"signature"`
	commitPeople
}

// filePushEntry is one file of a github.files.push call.
type filePushEntry struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Mode    string `json:"mode"`
}

// checkFilesPushArguments validates every argument before a credential is resolved, so an unusable path, a
// duplicate, an oversized file, or a total past maxFilesPushBytes never reaches GitHub.
func checkFilesPushArguments(a *filesPushArguments) error {
	if !validRef(a.Branch) {
		return invalidRequest("branch must be a branch name")
	}
	if strings.TrimSpace(a.Message) == "" || utf8.RuneCountInString(a.Message) > maxCommitMessage {
		return invalidRequest(fmt.Sprintf("message must hold between 1 and %d characters", maxCommitMessage))
	}
	if err := checkText("message", a.Message); err != nil {
		return err
	}
	if len(a.Files) == 0 || len(a.Files) > maxFilesPushCount {
		return invalidRequest(fmt.Sprintf("files must hold between 1 and %d files", maxFilesPushCount))
	}
	if a.ExpectedHeadSHA != "" && !validCommitSHA(a.ExpectedHeadSHA) {
		return invalidRequest("expected_head_sha must be a full commit SHA")
	}
	if err := a.commitPeople.check(); err != nil {
		return err
	}
	if err := checkSignature(a.Signature, a.commitPeople); err != nil {
		return err
	}
	return checkPushFiles(a.Files)
}

// checkPushFiles validates every file of a push and their combined size.
func checkPushFiles(files []filePushEntry) error {
	seen := map[string]bool{}
	total := 0
	for _, file := range files {
		if seen[file.Path] {
			return invalidRequest("files must not repeat a path: " + file.Path)
		}
		seen[file.Path] = true
		if err := checkPushFile(file); err != nil {
			return err
		}
		total += len(file.Content)
	}
	if total > maxFilesPushBytes {
		return invalidRequest(fmt.Sprintf("the combined content of every file must hold at most %d KiB",
			maxFilesPushBytes>>10))
	}
	return nil
}

func checkPushFile(file filePushEntry) error {
	if err := checkContentsPathArgument(file.Path); err != nil {
		return err
	}
	if isWorkflowPath(file.Path) {
		return invalidRequest(workflowPutMessage)
	}
	if isWorkflowParent(file.Path) {
		return invalidRequest(workflowParentMessage)
	}
	if err := checkFileMode(file); err != nil {
		return err
	}
	if file.Content == "" || len(file.Content) > maxContentsPutBytes {
		return invalidRequest(fmt.Sprintf("each file's content must hold between 1 byte and %d KiB",
			maxContentsPutBytes>>10))
	}
	return checkText("content", file.Content)
}

func invokeFilesPush(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
	raw json.RawMessage) (any, error) {
	var arguments filesPushArguments
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, unreadable(filesPush.ID)
	}
	bound, err := selectTarget(resolved, kindRepository, raw)
	if err != nil {
		return nil, err
	}
	if err := checkFilesPushArguments(&arguments); err != nil {
		return nil, err
	}
	client, err := openAt(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return bound.locate(client.pushFiles(ctx, &arguments))
}

// FilesPushed describes the commit github.files.push wrote, without any file's content.
type FilesPushed struct {
	Branch    string   `json:"branch"`
	CommitSHA string   `json:"commit_sha"`
	CommitURL string   `json:"commit_url,omitempty"`
	ParentSHA string   `json:"parent_sha"`
	Paths     []string `json:"paths"`
}

// gitRefHeadPath is the Git refs route of one branch, read and moved by github.files.push, escaped as one
// opaque path segment the way getTree escapes a ref: a slash inside the branch name becomes %2F rather than
// a further path segment, so it can never address another route.
func (c *Client) gitRefHeadPath(branch string) string {
	return c.repoPath("git/refs/heads/" + url.PathEscape(branch))
}

// branchHead reads the commit SHA a branch currently points at, through the Git refs API, so github.
// files.push always builds its commit on the branch's real, current head.
func (c *Client) branchHead(ctx context.Context, branch string) (string, error) {
	const op = "push repository files"
	var raw struct {
		Ref    string `json:"ref"`
		Object struct {
			SHA  string `json:"sha"`
			Type string `json:"type"`
		} `json:"object"`
	}
	if err := c.rest(ctx, op, c.gitRefHeadPath(branch), &raw); err != nil {
		return "", actionsFailure(err, contentsChangePermission)
	}
	if raw.Ref != "refs/heads/"+branch || raw.Object.Type != "commit" || !validCommitSHA(raw.Object.SHA) {
		return "", invalidEntry(op, "a branch")
	}
	return raw.Object.SHA, nil
}

// commitTreeSHA reads the tree SHA of one commit, through the Git commits API, so a new tree can be built
// above it with base_tree instead of repeating every entry the commit already has.
func (c *Client) commitTreeSHA(ctx context.Context, commit string) (string, error) {
	const op = "push repository files"
	var raw struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := c.rest(ctx, op, c.repoPath("git/commits/"+url.PathEscape(commit)), &raw); err != nil {
		return "", actionsFailure(err, contentsChangePermission)
	}
	if !validBlobSHA(raw.Tree.SHA) {
		return "", invalidEntry(op, "a commit")
	}
	return raw.Tree.SHA, nil
}

// createBlob creates one Git blob of a file's UTF-8 content, sent as utf-8 straight from the argument
// instead of base64, since github.files.push admits only text.
func (c *Client) createBlob(ctx context.Context, content string) (string, error) {
	const op = "push repository files"
	var raw struct {
		SHA string `json:"sha"`
	}
	if err := c.restChange(ctx, op, http.MethodPost, c.repoPath("git/blobs"),
		map[string]any{"content": content, "encoding": "utf-8"}, &raw); err != nil {
		return "", err
	}
	if !validBlobSHA(raw.SHA) {
		return "", invalidResponse(op, true)
	}
	return raw.SHA, nil
}

// createTree creates one new Git tree above baseTree with entries added or replaced, without repeating
// every entry the base tree already carries.
func (c *Client) createTree(ctx context.Context, baseTree string, entries []map[string]any) (string, error) {
	const op = "push repository files"
	var raw struct {
		SHA string `json:"sha"`
	}
	if err := c.restChange(ctx, op, http.MethodPost, c.repoPath("git/trees"),
		map[string]any{"base_tree": baseTree, "tree": entries}, &raw); err != nil {
		return "", err
	}
	if !validBlobSHA(raw.SHA) {
		return "", invalidResponse(op, true)
	}
	return raw.SHA, nil
}

// createCommit creates one new Git commit above tree with exactly one parent: the branch's head github.
// files.push read, so the commit it moves the branch to is always built on the branch's own history.
func (c *Client) createCommit(ctx context.Context, a *filesPushArguments, tree, parent string) (string, string, error) {
	const op = "push repository files"
	var raw struct {
		SHA     string `json:"sha"`
		HTMLURL string `json:"html_url"`
	}
	body := map[string]any{"message": a.Message, "tree": tree, "parents": []string{parent}}
	a.commitPeople.addTo(body)
	if a.Signature != "" {
		body["signature"] = a.Signature
	}
	if err := c.restChange(ctx, op, http.MethodPost, c.repoPath("git/commits"), body, &raw); err != nil {
		return "", "", err
	}
	if !validCommitSHA(raw.SHA) {
		return "", "", invalidResponse(op, true)
	}
	return raw.SHA, raw.HTMLURL, nil
}

// noBranchEffect names what a refused blob, tree, or commit creation means for github.files.push: only the
// final ref update ever moves the branch, so a refusal at an earlier step leaves it exactly as it was; a
// blob, a tree, or a commit the request already created may still exist as a loose Git object, but it has no
// effect on anything until a later commit and ref update reference it, so nothing needs to be undone by hand.
func (c *Client) noBranchEffect(err error, branch string) error {
	var failure *provider.Error
	if !errors.As(err, &failure) {
		return err
	}
	refused := *failure
	if failure.Class == provider.ClassPermission {
		refused.Message = contentsChangePermission
		return &refused
	}
	refused.Message = strings.TrimSuffix(refused.Message, uncertain) + "; branch " + branch + " is unchanged: " +
		"a blob, a tree, or a commit this request already created may still exist as a loose Git object with " +
		"no effect until referenced, so nothing needs to be undone"
	return &refused
}

// pushFiles writes every file of a as one commit on the bound repository's branch: it reads the branch's
// current head and tree, creates one blob per file and one new tree above it, creates one commit from that
// tree with the read head as its only parent, and moves the branch to it, fast-forward only. expected_head_sha,
// when given, is checked against the head as soon as it is read, before any blob is created, so a caller that
// already knows the branch moved fails cheaply instead of creating objects that would only be discarded; the
// final ref update still guards against a branch that moves after that check, whether or not it was given.
func (c *Client) pushFiles(ctx context.Context, a *filesPushArguments) (*FilesPushed, error) {
	head, err := c.branchHead(ctx, a.Branch)
	if err != nil {
		return nil, err
	}
	if a.ExpectedHeadSHA != "" && a.ExpectedHeadSHA != head {
		return nil, invalidRequest("branch " + a.Branch + " is at " + head + ", not the given expected_head_sha " +
			a.ExpectedHeadSHA + "; read it again and apply the change to its current head")
	}
	baseTree, err := c.commitTreeSHA(ctx, head)
	if err != nil {
		return nil, err
	}
	entries := make([]map[string]any, 0, len(a.Files))
	paths := make([]string, 0, len(a.Files))
	for _, file := range a.Files {
		blob, err := c.createBlob(ctx, file.Content)
		if err != nil {
			return nil, c.noBranchEffect(err, a.Branch)
		}
		entries = append(entries, map[string]any{"path": file.Path, "mode": file.gitMode(), "type": "blob", "sha": blob})
		paths = append(paths, file.Path)
	}
	tree, err := c.createTree(ctx, baseTree, entries)
	if err != nil {
		return nil, c.noBranchEffect(err, a.Branch)
	}
	commitSHA, commitURL, err := c.createCommit(ctx, a, tree, head)
	if err != nil {
		return nil, a.commitPeople.scrub(c.noBranchEffect(err, a.Branch))
	}
	if err := c.fastForwardRef(ctx, a.Branch, commitSHA); err != nil {
		return nil, err
	}
	return &FilesPushed{Branch: a.Branch, CommitSHA: commitSHA, CommitURL: commitURL, ParentSHA: head,
		Paths: paths}, nil
}
