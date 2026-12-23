package github

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// releaseCreatedOutput is the answer of a release read plus not_applied.
var releaseCreatedOutput = json.RawMessage(strings.Replace(string(releasesGet.OutputSchema), `"properties":{`,
	`"properties":{"not_applied":`+stringListSchema+`,`, 1))

// ReleaseCreated is the answer of github.releases.create.
type ReleaseCreated struct {
	Release
	NotApplied []string `json:"not_applied,omitempty"`
}

var releasesCreate = capability.Descriptor{
	ID:      Provider + ".releases.create",
	Version: 1,
	Title:   "Create a GitHub release",
	Description: "Cut one release from a tag of a repository a connection allows; a repeated call " +
		"with the same tag is refused with a clear message instead of making a second attempt, because GitHub " +
		"already holds one release per tag. When the tag does not exist yet, GitHub creates it at target when " +
		"the release is published",
	Tags:     []string{"github", "releases", "create"},
	Risk:     changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: inputSchema(`"tag":`+refSchema+`,"target":`+refSchema+`,"name":`+releaseNameSchema+`,`+
		`"body":`+bodySchema+`,"draft":{"type":"boolean"},"prerelease":{"type":"boolean"},`+
		`"generate_notes":{"type":"boolean"},"make_latest":`+makeLatestSchema+`,`+
		`"discussion_category_name":{"type":"string","minLength":1,"maxLength":100}`, "tag"),
	OutputSchema: releaseCreatedOutput,
	Arguments: []capability.Argument{
		{Name: "tag", Description: "Tag to cut the release from; GitHub creates it at target if it does not " +
			"exist yet", Required: true},
		{Name: "target", Description: "Branch or commit the tag is created at when it does not exist yet; " +
			"the repository's default branch when omitted"},
		{Name: "name", Description: "Release name, at most 256 characters, untrusted data; the tag when omitted"},
		{Name: "body", Description: "Release notes in Markdown, at most 65536 characters; stored as given"},
		{Name: "draft", Description: "true creates it unpublished; false when omitted"},
		{Name: "prerelease", Description: "true marks it a prerelease; false when omitted"},
		{Name: "generate_notes", Description: "true has GitHub generate notes from merged pull requests and " +
			"append them to body"},
		{Name: "make_latest", Description: "true, false, or legacy; GitHub's default when omitted"},
		{Name: "discussion_category_name", Description: "Existing discussion category of the repository; " +
			"GitHub opens a discussion in it and links it to the release"},
	},
	Fields: append(slices.Clone(releasesGet.Fields), capability.Field{Name: "not_applied", Description: "Requested " +
		"values GitHub's answer does not show; the release exists, so do not create it again"}),
	Examples: []capability.Example{{
		Description: "Publish a release from an existing tag",
		Arguments:   json.RawMessage(`{"tag":"v1.2.0","name":"v1.2.0"}`),
	}},
}

func checkReleasesCreateArguments(a *releaseArguments, _ target) error {
	if !validRef(a.Tag) {
		return invalidRequest("tag must be a usable ref name")
	}
	if a.Target != "" && !validRef(a.Target) {
		return invalidRequest("target must be a branch name or a commit SHA")
	}
	if a.Name != nil {
		if err := checkBoundedText("name", *a.Name, maxReleaseName); err != nil {
			return err
		}
	}
	if a.Body != nil {
		if err := checkBoundedText("body", *a.Body, maxBodyLength); err != nil {
			return err
		}
	}
	if a.DiscussionCategoryName != "" &&
		(strings.TrimSpace(a.DiscussionCategoryName) == "" || hasControl(a.DiscussionCategoryName)) {
		return invalidRequest("discussion_category_name must be the name of a discussion category")
	}
	return checkMakeLatest(a.MakeLatest)
}

// createPayload is the REST body a create sends. tag is always sent; every other field travels only when
// given, so GitHub's own defaults apply to the rest.
func (a *releaseArguments) createPayload() map[string]any {
	payload := map[string]any{"tag_name": a.Tag}
	if a.Target != "" {
		payload["target_commitish"] = a.Target
	}
	if a.Name != nil {
		payload["name"] = *a.Name
	}
	if a.Body != nil {
		payload["body"] = *a.Body
	}
	if a.Draft != nil {
		payload["draft"] = *a.Draft
	}
	if a.Prerelease != nil {
		payload["prerelease"] = *a.Prerelease
	}
	if a.GenerateNotes {
		payload["generate_release_notes"] = true
	}
	if a.MakeLatest != "" {
		payload["make_latest"] = a.MakeLatest
	}
	if a.DiscussionCategoryName != "" {
		payload["discussion_category_name"] = a.DiscussionCategoryName
	}
	return payload
}

// createRelease sends the create request directly, instead of through restChange, so a 422 answer can be
// read once and, when it names an existing release for the tag, turned into a clear refusal instead of the
// generic "rejected as invalid" message; the request is still sent exactly once. Every other status is
// classified exactly like restChange would.
func (c *Client) createRelease(ctx context.Context, a *releaseArguments) (*Release, error) {
	const op = "create release"
	payload, err := json.Marshal(a.createPayload())
	if err != nil {
		return nil, providerError(op, "the request could not be built")
	}
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, provider.Waited(op, "GitHub", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoints.rest+c.repoPath("releases"),
		bytes.NewReader(payload))
	if err != nil {
		return nil, providerError(op, "the request could not be built")
	}
	c.authorize(req)
	req.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(req)
	defer c.limiter.HoldFor(mutationInterval)
	if err != nil {
		failure := provider.Transport(op, "GitHub", err)
		if failure.MayHaveArrived() {
			failure.Message += uncertain
		}
		return nil, failure
	}
	defer response.Body.Close()
	c.observeRateLimit(response.Header)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		if response.StatusCode == http.StatusUnprocessableEntity && bytes.Contains(data, []byte(`"already_exists"`)) {
			return nil, invalidRequest("GitHub already holds a release for tag " + a.Tag +
				"; update or delete that release instead of creating another")
		}
		response.Body = io.NopCloser(bytes.NewReader(data))
		return nil, actionsFailure(c.statusError(op, response, true), releasesChangePermission)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil || len(data) > maxResponseBytes {
		return nil, &provider.Error{Class: provider.ClassInvalidResponse, Op: op,
			Message: "the GitHub response could not be read within the size limit" + uncertain}
	}
	var raw releaseJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, invalidResponse(op, true)
	}
	return releaseView(op, raw, true)
}

// createReleaseReporting names a requested discussion GitHub's answer does not link, as for a draft.
func (c *Client) createReleaseReporting(ctx context.Context, a *releaseArguments) (*ReleaseCreated, error) {
	release, err := c.createRelease(ctx, a)
	if err != nil {
		return nil, err
	}
	created := &ReleaseCreated{Release: *release}
	if a.DiscussionCategoryName != "" && release.Links["discussion_url"] == "" {
		created.NotApplied = []string{"discussion_category_name"}
	}
	return created, nil
}
