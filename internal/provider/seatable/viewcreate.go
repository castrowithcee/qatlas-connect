package seatable

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

var viewsCreate = viewMutationDescriptor("create", capability.EffectCreate, capability.IdempotencyNonIdempotent, false,
	"Create an empty view with a name in a table allowed by the connection; set filters, sorts and hidden columns with update",
	`{"type":"object","properties":{"table":`+tableSelectionSchema+`,"name":`+viewNameSchema+
		`,"type":{"type":"string","enum":["table","archive"]},"is_locked":{"type":"boolean"}`+
		`},"required":["name"],"additionalProperties":false}`,
	`{"type":"object","properties":{"created":{"type":"boolean"}},"required":["created"],"additionalProperties":false}`,
	[]capability.Argument{viewTableArg, {Name: "name", Description: "Name of the new view", Required: true},
		{Name: "type", Description: "table (default) for a normal view, archive for a view on the big data storage of the base"},
		{Name: "is_locked", Description: "true locks the view against changes; views.update cannot unlock it"}},
	json.RawMessage(`{"name":"Offene Posten"}`))

// viewCreateSettings are the settings only views.create takes, under the names SeaTable uses.
type viewCreateSettings struct {
	Type     string `json:"type,omitempty"`
	IsLocked *bool  `json:"is_locked,omitempty"`
}

type viewCreateBody struct {
	Name string `json:"name"`
	viewCreateSettings
}

func checkViewCreate(input ViewInput) error {
	if !validName(input.Name) || strings.Contains(input.Name, "/") {
		return errors.New("a view name has 1 to 255 printable characters without '/'")
	}
	if input.Type != "" && input.Type != "table" && input.Type != "archive" {
		return errors.New("a view type is table or archive")
	}
	return nil
}

// CreateView sends exactly one request that creates an empty view.
func (c *Client) CreateView(ctx context.Context, op string, input ViewInput) error {
	if err := checkViewRequest(op, "create", input); err != nil {
		return err
	}
	scoped, err := c.resolveViewTable(ctx, op, input.Table)
	if err != nil {
		return err
	}
	if scoped.selected.view != "" {
		return providerError(op, "a table selection narrowed to one view cannot create views")
	}
	if c.scope.claimsViewName(scoped.table, input.Name) {
		return providerError(op, errViewNameClaimed)
	}
	body, err := json.Marshal(viewCreateBody{Name: input.Name, viewCreateSettings: input.viewCreateSettings})
	if err != nil {
		return providerError(op, "the request could not be built")
	}
	path := gatewayPath + url.PathEscape(scoped.access.uuid) + viewsPath + "?" + scoped.query().Encode()
	return c.changeOnce(ctx, op, http.MethodPost, path, scoped.access.token, body, viewUncertain)
}
