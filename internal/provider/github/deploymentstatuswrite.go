package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// github.deployment-statuses.create sets one status on an existing deployment, offered only where a
// connection's tools list names it. A status can satisfy a branch rule that requires a successful deployment,
// so every call is confirmed. The addresses are stored by GitHub and never fetched here, and the deprecated
// target_url is not offered.

const maxDeploymentStatusAddressLength = 2048

const (
	deploymentStatusWritePermission = "GitHub refused this deployment status; setting one needs repo or " +
		"repo_deployment on a classic token, or Deployments: read and write on a fine-grained token"
	deploymentStatusRejected = "GitHub rejected the deployment status; an argument may be invalid for this " +
		"deployment; nothing was set"
)

var deploymentStatusStates = []string{"error", "failure", "inactive", "in_progress", "queued", "pending", "success"}

const deploymentStatusAddressSchema = `{"type":"string","minLength":1,"maxLength":2048}`

var deploymentStatusesCreate = capability.Descriptor{
	ID:      Provider + ".deployment-statuses.create",
	Version: 1,
	Title:   "Set a GitHub deployment status",
	Description: "Set one status on a deployment of a repository a connection allows, by id; the deployment is " +
		"read first and nothing is sent when it is missing or belongs to another repository; offered only " +
		"where a connection's tools list names it. A status can satisfy a branch rule that requires a " +
		"successful deployment, so set it only for a deployment that really reached that state. Every call " +
		"adds another status, and a repeated call is not deduplicated; the addresses are stored and never fetched",
	Tags:                  []string{"github", "actions", "deployments", "deployment-statuses", "create"},
	Risk:                  guardedRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent, deploymentSensitivity),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: inputSchema(`"deployment_id":`+actionsIDSchema+`,"state":{"type":"string","enum":["error",`+
		`"failure","inactive","in_progress","queued","pending","success"]},"description":{"type":"string",`+
		`"maxLength":140},"environment":`+environmentNameSchema+`,"environment_url":`+deploymentStatusAddressSchema+
		`,"log_url":`+deploymentStatusAddressSchema+`,"auto_inactive":{"type":"boolean"}`, "deployment_id", "state"),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + deploymentStatusProperties +
		`},"required":["id"],"additionalProperties":false}`),
	Arguments: []capability.Argument{deploymentIDArgument,
		{Name: "state", Description: "error, failure, inactive, in_progress, queued, pending, or success",
			Required: true},
		{Name: "description", Description: "Short description, at most 140 characters"},
		{Name: "environment", Description: "Environment name, 1 to 255 characters; the deployment's environment " +
			"when omitted"},
		{Name: "environment_url", Description: "http or https address of the deployed environment, at most 2048 " +
			"characters; stored, never fetched"},
		{Name: "log_url", Description: "http or https address of the deployment's output, at most 2048 " +
			"characters; stored, never fetched"},
		{Name: "auto_inactive", Description: "True to mark earlier non-transient, non-production statuses of " +
			"the environment inactive; GitHub's default when omitted"},
	},
	Fields: deploymentStatusFields,
	Examples: []capability.Example{{Description: "Mark a deployment as succeeded",
		Arguments: json.RawMessage(`{"deployment_id":1234567890,"state":"success"}`)}},
}

type deploymentStatusArguments struct {
	DeploymentID   int64   `json:"deployment_id"`
	State          string  `json:"state"`
	Description    *string `json:"description"`
	Environment    *string `json:"environment"`
	EnvironmentURL *string `json:"environment_url"`
	LogURL         *string `json:"log_url"`
	AutoInactive   *bool   `json:"auto_inactive"`
}

func checkDeploymentStatusAddress(name string, value *string) error {
	if value == nil {
		return nil
	}
	parsed, err := url.Parse(*value)
	if checkText(name, *value) != nil || err != nil || *value == "" ||
		len([]rune(*value)) > maxDeploymentStatusAddressLength ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return invalidRequest(name + " must be an http or https address of at most 2048 characters")
	}
	return nil
}

func (a *deploymentStatusArguments) check() error {
	if a.DeploymentID <= 0 {
		return invalidRequest("deployment_id must be a deployment id")
	}
	valid := false
	for _, state := range deploymentStatusStates {
		valid = valid || a.State == state
	}
	if !valid {
		return invalidRequest("state must be " + strings.Join(deploymentStatusStates, ", "))
	}
	if err := checkCommitStatusText("description", a.Description, maxStatusDescriptionLength, false); err != nil {
		return err
	}
	if a.Environment != nil {
		if err := checkEnvironmentName(&environmentsArguments{Environment: *a.Environment}, target{}, allowlist{}); err != nil {
			return err
		}
	}
	if err := checkDeploymentStatusAddress("environment_url", a.EnvironmentURL); err != nil {
		return err
	}
	return checkDeploymentStatusAddress("log_url", a.LogURL)
}

// createDeploymentStatus reads the deployment of the bound repository first and sends the POST only after
// that read answered it; the POST is sent once and never repeated, since a retry could add a second status.
func (c *Client) createDeploymentStatus(ctx context.Context, a *deploymentStatusArguments) (*DeploymentStatus, error) {
	const op = "create deployment status"
	if _, err := c.getDeployment(ctx, a.DeploymentID); err != nil {
		return nil, err
	}
	body := map[string]any{"state": a.State}
	for key, value := range map[string]*string{"description": a.Description, "environment": a.Environment,
		"environment_url": a.EnvironmentURL, "log_url": a.LogURL} {
		if value != nil {
			body[key] = *value
		}
	}
	if a.AutoInactive != nil {
		body["auto_inactive"] = *a.AutoInactive
	}
	var raw deploymentStatusRaw
	path := c.repoPath(strings.TrimPrefix(deploymentRest(a.DeploymentID), "/") + "/statuses")
	if err := c.restChange(ctx, op, http.MethodPost, path, body, &raw); err != nil {
		var failure *provider.Error
		if errors.As(err, &failure) && failure.Message == rejectedMessage {
			refused := *failure
			refused.Message = deploymentStatusRejected
			return nil, &refused
		}
		return nil, actionsFailure(err, deploymentStatusWritePermission)
	}
	// The status exists once GitHub answered, so an answer that cannot be shown leaves the outcome open.
	if raw.check(c, op, a.DeploymentID, 0) != nil {
		return nil, invalidResponse(op, true)
	}
	view := raw.project()
	return &view, nil
}

// deploymentStatusCreateHandler validates before the connection's secret is resolved.
func deploymentStatusCreateHandler(id string) capability.Handler {
	return func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
		raw json.RawMessage) (any, error) {
		var arguments deploymentStatusArguments
		if err := json.Unmarshal(raw, &arguments); err != nil {
			return nil, unreadable(id)
		}
		bound, err := selectTarget(resolved, kindRepository, raw)
		if err != nil {
			return nil, err
		}
		if err := arguments.check(); err != nil {
			return nil, err
		}
		client, err := openAt(ctx, resolved, secrets, red, bound)
		if err != nil {
			return nil, err
		}
		return bound.locate(client.createDeploymentStatus(ctx, &arguments))
	}
}
