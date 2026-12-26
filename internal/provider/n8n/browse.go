package n8n

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// maxBrowseText bounds a project or workflow name n8n sent, shown to a person choosing a target.
const maxBrowseText = 200

func browseText(value string) string {
	value = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return ' '
		}
		return r
	}, value))
	if len(value) > maxBrowseText {
		cut := maxBrowseText
		for !utf8.RuneStart(value[cut]) {
			cut--
		}
		value = strings.TrimSpace(value[:cut])
	}
	return value
}

// listTargets reads one page of the instance's projects, folders, or workflows with the API key alone, never
// through the connection's targets, so a person finds an entry the targets do not name yet. Only workflows are
// searchable on the server (name). Workflows are listed below a project only: a workflow of an instance without
// the Projects feature is chosen by ID or URL instead.
func listTargets(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
	req config.TargetListRequest) (config.TargetPage, error) {
	if len(req.Cursor) > maxCursorLength {
		return config.TargetPage{}, invalidRequest("the target cursor is not a page of this provider")
	}
	parentKind, parentID, err := targetParent(req)
	if err != nil {
		return config.TargetPage{}, err
	}
	if resolved == nil {
		return config.TargetPage{}, providerError("open", "no connection was selected")
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return config.TargetPage{}, err
	}
	client.scope = scope{}
	switch req.Kind {
	case "project":
		return client.listProjectTargets(ctx, req.Cursor)
	case "workflow":
		return client.listWorkflowTargets(ctx, parentID, req)
	}
	return client.listFolderTargets(ctx, parentKind, parentID, req.Cursor)
}

// targetParent checks the kind of a list request and its parent before anything is read.
func targetParent(req config.TargetListRequest) (kind, id string, err error) {
	parent := strings.TrimSpace(req.Parent)
	switch req.Kind {
	case "project":
		return "", "", nil
	case "workflow":
		if kind, id, err = parseTarget(parent); err != nil || kind != "project" {
			return "", "", invalidRequest("the parent of a workflow must be project/PROJECT_ID")
		}
	case "folder":
		if parent == "" {
			return "", "", nil
		}
		if kind, id, err = parseTarget(parent); err != nil || kind != "project" && kind != "folder" {
			return "", "", invalidRequest("the parent of a folder must be project/PROJECT_ID or folder/FOLDER_ID")
		}
	default:
		return "", "", invalidRequest("the kind is not one this provider offers")
	}
	return kind, id, nil
}

func pageQuery(cursor string) url.Values {
	query := url.Values{"limit": {strconv.Itoa(defaultListLimit)}}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	return query
}

func (c *Client) listProjectTargets(ctx context.Context, cursor string) (config.TargetPage, error) {
	var page projectsPageJSON
	if err := c.get(ctx, "list project targets", "/projects", pageQuery(cursor), &page, maxResponseBytes); err != nil {
		return config.TargetPage{}, err
	}
	entries := make([]config.TargetEntry, 0, len(page.Data))
	for _, p := range page.Data {
		if validTargetID(p.ID) {
			entries = append(entries, config.TargetEntry{Target: projectPrefix + p.ID,
				Name: browseText(p.Name), Kind: "project", HasChildren: true})
		}
	}
	return config.TargetPage{Entries: entries, Next: page.NextCursor}, nil
}

func (c *Client) listWorkflowTargets(ctx context.Context, projectID string,
	req config.TargetListRequest) (config.TargetPage, error) {
	query := pageQuery(req.Cursor)
	query.Set("projectId", projectID)
	if req.Query != "" {
		query.Set("name", req.Query)
	}
	var page workflowsPageJSON
	if err := c.get(ctx, "list workflow targets", "/workflows", query, &page, maxResponseBytes); err != nil {
		return config.TargetPage{}, err
	}
	entries := make([]config.TargetEntry, 0, len(page.Data))
	for _, w := range page.Data {
		if !validTargetID(w.ID) || w.IsArchived {
			continue
		}
		// The server filter is a courtesy: a row that reports other projects only is not listed here.
		if ids := w.projectIDs(); len(ids) > 0 && !contains(ids, projectID) {
			continue
		}
		entries = append(entries, config.TargetEntry{Target: workflowPrefix + w.ID, Name: browseText(w.Name),
			Kind: "workflow"})
	}
	return config.TargetPage{Entries: entries, Next: page.NextCursor, ServerSearch: req.Query != ""}, nil
}

// resolveTargetURL reads project, folder, and workflow from a URL of the editor without a request. The n8n editor
// routes (n8n-io/n8n, packages/frontend/editor-ui src/app/router.ts and
// src/features/collaboration/projects/projects.routes.ts) are /workflow/:workflowId/:nodeId? and
// /projects/:projectId/(workflows|credentials|executions|folders/:folderId/workflows|variables|settings); no
// route carries a workflow and a project. Only the instance's own origin and path prefix count.
func resolveTargetURL(_ context.Context, resolved *config.Resolved, _ *secret.Resolver, _ *redact.Redactor,
	origin, rawURL string) ([]config.TargetEntry, error) {
	if origin == "" && resolved != nil {
		origin = resolved.BaseURL
	}
	base, err := parseInstance(origin)
	if err != nil {
		return nil, nil
	}
	service, err := url.Parse(base)
	if err != nil {
		return nil, nil
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Host, service.Host) {
		return nil, nil
	}
	rest, ok := strings.CutPrefix(parsed.EscapedPath(), service.EscapedPath())
	if !ok || (rest != "" && !strings.HasPrefix(rest, "/")) {
		return nil, nil
	}
	return editorRoute(strings.Split(strings.Trim(rest, "/"), "/")), nil
}

// editorRoute names the target of the path segments of an editor route below the instance's prefix.
func editorRoute(segments []string) []config.TargetEntry {
	if len(segments) < 2 {
		return nil
	}
	route, raw := segments[0], segments[1]
	if route == "projects" && len(segments) > 3 && segments[2] == "folders" {
		route, raw = "folders", segments[3]
	}
	id, err := url.PathUnescape(raw)
	if err != nil || !validTargetID(id) {
		return nil
	}
	switch {
	case route == "projects":
		return []config.TargetEntry{{Target: projectPrefix + id, Name: id, Kind: "project", HasChildren: true}}
	case route == "folders":
		return []config.TargetEntry{{Target: folderPrefix + id, Name: id, Kind: "folder", HasChildren: true}}
	case route == "workflow" && id != "new":
		return []config.TargetEntry{{Target: workflowPrefix + id, Name: id, Kind: "workflow"}}
	}
	return nil
}
