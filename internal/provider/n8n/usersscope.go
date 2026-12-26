package n8n

import (
	"context"
	"net/url"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// refuseUserOwningExcluded stops the deletion of a user together with their resources when that would delete
// something excluded: the user belongs to an excluded project, to a project that owns an excluded workflow, or
// to a project that holds, or may hold, an excluded folder. This is narrower than n8n, which deletes only the
// personal project, because the type of a project is not part of this proof. Transferring the resources to a
// reachable project does not come here. The refusal names neither the user's project nor the excluded object.
func (c *Client) refuseUserOwningExcluded(ctx context.Context, op, userID string) error {
	if !c.scope.hasExclusions() {
		return nil
	}
	refusal := invalidRequest("the user owns objects outside the targets of this connection, so their " +
		"resources cannot be deleted")
	checked := map[string]bool{}
	member := func(projectID string) (bool, error) {
		if checked[projectID] {
			return false, nil
		}
		in, err := c.userInProject(ctx, op, projectID, userID)
		checked[projectID] = !in
		return in, err
	}
	if err := c.refuseExcludedFolderMember(ctx, op, member, refusal); err != nil {
		return err
	}
	for _, projectID := range c.scope.excludedProjects {
		if in, err := member(projectID); err != nil || in {
			return orRefusal(err, refusal)
		}
	}
	for _, workflowID := range c.scope.excludedWorkflows {
		workflow, err := c.fetchWorkflow(ctx, op, workflowID)
		if err != nil {
			if failure, ok := err.(*provider.Error); ok && failure.Class == provider.ClassNotFound {
				continue
			}
			return err
		}
		owners, placed := workflow.ownerProjectIDs()
		if !placed {
			return refusal
		}
		for _, projectID := range owners {
			if in, err := member(projectID); err != nil || in {
				return orRefusal(err, refusal)
			}
		}
	}
	return nil
}

// orRefusal returns err when there is one and the refusal otherwise.
func orRefusal(err, refusal error) error {
	if err != nil {
		return err
	}
	return refusal
}

// refuseExcludedFolderMember refuses a member of a project that holds an excluded folder or whose folders cannot
// be read. A folder ID names no project and the Public API names no personal project of a user, so every
// project of the instance is looked at. A project list that cannot be read to its end proves nothing.
func (c *Client) refuseExcludedFolderMember(ctx context.Context, op string,
	member func(string) (bool, error), refusal error) error {
	if len(c.scope.excludedFolders) == 0 {
		return nil
	}
	cursor := ""
	for i := 0; i < maxMemberLookupPages; i++ {
		query := url.Values{"limit": {strconv.Itoa(maxListLimit)}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		var page projectsPageJSON
		if err := c.get(ctx, op, "/projects", query, &page, maxResponseBytes); err != nil {
			if unplaceable(err) {
				return refusal
			}
			return err
		}
		for _, p := range page.Data {
			if !validTargetID(p.ID) {
				return refusal
			}
			held, err := c.holdsExcludedFolder(ctx, op, p.ID)
			if err != nil {
				return err
			}
			if !held {
				continue
			}
			if in, err := member(p.ID); err != nil || in {
				return orRefusal(err, refusal)
			}
		}
		if page.NextCursor == "" {
			return nil
		}
		cursor = page.NextCursor
	}
	return refusal
}
