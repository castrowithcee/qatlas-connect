package seatable

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

const linkTargetMetadata = `{"metadata":{"tables":[
 {"_id":"0000","name":"Kunden","columns":[{"key":"0000","name":"Name","type":"text"},
  {"key":"a2","name":"Notiz","type":"text"},
  {"key":"l1","name":"Tickets","type":"link","data":{"table_id":"0000","other_table_id":"0001","link_id":"lk01"}}],"views":[]},
 {"_id":"0001","name":"Tickets","columns":[{"key":"0000","name":"Titel","type":"text"}],
  "views":[{"_id":"vw01","name":"Offene"}]}
]}}`

const duplicateStep = "duplicate table"

// linkChanges are the changes of Kunden that also create, change, or remove a column of Tickets.
var linkChanges = map[string]func(context.Context, *Client) error{
	"create link column": func(ctx context.Context, c *Client) error {
		return c.CreateColumn(ctx, "create", ColumnInput{Table: "Kunden", Name: "Neu", Type: "link",
			Data: &ColumnData{LinkTable: "Tickets"}})
	},
	"turn into link column": func(ctx context.Context, c *Client) error {
		return c.UpdateColumn(ctx, "update", ColumnInput{Table: "Kunden", Column: "Notiz", Type: "link",
			Data: &ColumnData{LinkTable: "id:0001"}})
	},
	"rename link column": func(ctx context.Context, c *Client) error {
		return c.UpdateColumn(ctx, "update", ColumnInput{Table: "Kunden", Column: "Tickets", Name: "Z"})
	},
	"delete link column": func(ctx context.Context, c *Client) error {
		return c.DeleteColumn(ctx, "delete", ColumnInput{Table: "Kunden", Column: "Tickets"})
	},
	"delete table": func(ctx context.Context, c *Client) error {
		return c.DeleteTable(ctx, "delete", TableInput{Table: "Kunden"})
	},
	duplicateStep: func(ctx context.Context, c *Client) error {
		return c.DuplicateTable(ctx, "duplicate", TableInput{Table: "Kunden"})
	},
}

// runLinkChange runs one change and returns how many changing requests it sent.
func runLinkChange(t *testing.T, change func(context.Context, *Client) error, targets []string) (int, error) {
	t.Helper()
	sent := 0
	serveBase(t, func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == metaRoute(salesBase) {
			return jsonResponse(http.StatusOK, linkTargetMetadata), nil
		}
		sent++
		return jsonResponse(http.StatusOK, `{"success":true}`), nil
	})
	err := change(context.Background(), linksClient(t, targets...))
	return sent, err
}

func TestLinkChangesAreRefusedWithOnlyAViewOfTheLinkedTable(t *testing.T) {
	named := regexp.MustCompile(`Tickets|Offene|0001|vw01`)
	for _, view := range []string{"Tickets/Offene", "id:0001/id:vw01"} {
		for name, change := range linkChanges {
			t.Run(view+"/"+name, func(t *testing.T) {
				sent, err := runLinkChange(t, change, []string{"Kunden", view})
				if err == nil || sent != 0 {
					t.Fatalf("%v, %d changes, want a refusal", err, sent)
				}
				if named.MatchString(err.Error()) {
					t.Errorf("the refusal names the linked table: %v", err)
				}
			})
		}
	}
}

func TestLinkChangesPassWithTheLinkedTableAsTarget(t *testing.T) {
	for _, targets := range [][]string{{"Kunden", "Tickets"}, {"Kunden", "Tickets/Offene", "Tickets"}, {"*"}} {
		for name, change := range linkChanges {
			if name == duplicateStep && targets[0] != "*" {
				// A copy is never part of an allow-list, so it needs the whole base.
				continue
			}
			t.Run(strings.Join(targets, ",")+"/"+name, func(t *testing.T) {
				if sent, err := runLinkChange(t, change, targets); err != nil || sent != 1 {
					t.Errorf("%v, %d changes, want one", err, sent)
				}
			})
		}
	}
}
