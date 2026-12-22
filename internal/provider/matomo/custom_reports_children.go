package matomo

import (
	"context"
	"net/url"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// addChildReports checks the child report IDs of an update and adds them when given.
func addChildReports(params url.Values, ids []int) error {
	if ids == nil {
		return nil
	}
	if len(ids) < 1 || len(ids) > maxCustomReportItems {
		return invalidArgument("subCategoryReportIds must hold 1 to 100 report IDs")
	}
	for i, id := range ids {
		if id < 1 || id > maxCustomReportID || slices.Index(ids, id) != i {
			return invalidArgument("subCategoryReportIds must hold different positive integer report IDs")
		}
		params.Set("subCategoryReportIds["+strconv.Itoa(i)+"]", strconv.Itoa(id))
	}
	return nil
}

// provenReports proves the report and then each child report, one read per different ID, before a change follows.
func provenReports(ctx context.Context, client *Client, resolved *config.Resolved, op string, req requirement, site, id int,
	children []int) error {
	if err := provenReport(ctx, client, resolved, op, req, site, id); err != nil {
		return err
	}
	for _, child := range children {
		if child == id {
			continue
		}
		if err := provenReport(ctx, client, resolved, op, req, site, child); err != nil {
			return err
		}
	}
	return nil
}
