package n8n

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// maxFolderOwnerPages bounds the project pages searched for the project of a folder.
const maxFolderOwnerPages = 20

// listFolderTargets lists the folders directly below a project or folder; without a parent those at the top of
// the personal project. A cursor is the number of rows read, below a folder preceded by its project, which a
// folder ID does not name.
func (c *Client) listFolderTargets(ctx context.Context, parentKind, parentID, cursor string) (config.TargetPage, error) {
	projectID, below := personalProject, rootFolderID
	switch parentKind {
	case "project":
		projectID = parentID
	case "folder":
		below = parentID
		var found bool
		if projectID, cursor, found = strings.Cut(cursor, " "); !found {
			projectID, cursor = "", ""
		}
	}
	if projectID != "" && !validTargetID(projectID) {
		return config.TargetPage{}, invalidRequest("the target cursor is not a page of this provider")
	}
	skip := 0
	if cursor != "" {
		var err error
		if skip, err = strconv.Atoi(cursor); err != nil || skip < 0 {
			return config.TargetPage{}, invalidRequest("the target cursor is not a page of this provider")
		}
	}
	if projectID == "" {
		return c.findFolderTargets(ctx, below)
	}
	page, next, err := c.folderTargetPage(ctx, projectID, below, skip)
	if parentKind == "folder" && next != "" {
		next = projectID + " " + next
	}
	return config.TargetPage{Entries: page, Next: next}, err
}

// findFolderTargets searches the personal project and then every listed project for the folders below a folder.
func (c *Client) findFolderTargets(ctx context.Context, below string) (config.TargetPage, error) {
	ids, cursor := []string{personalProject}, ""
	for i := 0; ; i++ {
		for _, id := range ids {
			entries, next, err := c.folderTargetPage(ctx, id, below, 0)
			if err != nil && !unplaceable(err) {
				return config.TargetPage{}, err
			}
			if len(entries) > 0 {
				if next != "" {
					next = id + " " + next
				}
				return config.TargetPage{Entries: entries, Next: next}, nil
			}
		}
		if i == maxFolderOwnerPages || i > 0 && cursor == "" {
			return config.TargetPage{}, nil
		}
		var page projectsPageJSON
		if err := c.get(ctx, "list folder targets", "/projects", pageQuery(cursor), &page, maxResponseBytes); err != nil {
			// Without the Projects feature the personal project is the only one.
			if unplaceable(err) {
				return config.TargetPage{}, nil
			}
			return config.TargetPage{}, err
		}
		ids, cursor = nil, page.NextCursor
		for _, p := range page.Data {
			if validTargetID(p.ID) {
				ids = append(ids, p.ID)
			}
		}
	}
}

// folderTargetPage reads one page of the folders directly below below in a project, and the rows to skip for
// the next one, "" on the last. The server filter is a courtesy, so each row's own parent decides.
func (c *Client) folderTargetPage(ctx context.Context, projectID, below string,
	skip int) ([]config.TargetEntry, string, error) {
	filter, err := json.Marshal(map[string]string{"parentFolderId": below})
	if err != nil {
		return nil, "", providerError("list folder targets", "the request could not be built")
	}
	query := url.Values{"select": {`["id","name","parentFolder","subFolderCount"]`}, "filter": {string(filter)},
		"skip": {strconv.Itoa(skip)}, "take": {strconv.Itoa(defaultListLimit)}}
	var page foldersPageJSON
	if err := c.get(ctx, "list folder targets", foldersPath(projectID), query, &page, maxResponseBytes); err != nil {
		return nil, "", folderError(err)
	}
	if below == rootFolderID {
		below = ""
	}
	var entries []config.TargetEntry
	for _, f := range page.Data {
		if parent, reported := f.parent(); validTargetID(f.ID) && reported && parent == below {
			entries = append(entries, config.TargetEntry{Target: folderPrefix + f.ID, Name: browseText(f.Name),
				Kind: "folder", HasChildren: f.SubFolderCount == nil || *f.SubFolderCount > 0})
		}
	}
	next, read := "", skip+len(page.Data)
	if len(page.Data) > 0 && page.Count != nil && read < *page.Count {
		next = strconv.Itoa(read)
	}
	return entries, next, nil
}
