package dav

import (
	"context"
	"regexp"
	"sort"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const (
	// MaxNameLength and MaxDescriptionLength cap a reported display name and description in bytes.
	MaxNameLength        = 256
	MaxDescriptionLength = 1024
	maxNameListed        = 32
)

// Collection is one allow-listed calendar or address book.
type Collection struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Color       string `json:"color,omitempty"`

	Components []string `json:"components,omitempty"`
	CollectionProperties
}

// CollectionsPage is the result of one list operation.
type CollectionsPage struct {
	Collections []Collection `json:"collections"`
	Count       int          `json:"count"`
}

// List runs the discovery chain and reports the allow-listed collections of one kind.
func (c *Client) List(ctx context.Context, calendars bool) (*CollectionsPage, error) {
	allowed := c.Scope.Of(calendars)
	return c.Collect(ctx, calendars, func(id string) bool { return contains(allowed, id) })
}

// Collect runs the discovery chain and reports the collections of one kind that keep accepts.
func (c *Client) Collect(ctx context.Context, calendars bool, keep func(id string) bool) (*CollectionsPage, error) {
	op, body := "list address books", AddressbooksBody
	if calendars {
		op, body = "list calendars", CalendarsBody
	}
	home, err := c.Home(ctx, op, calendars)
	if err != nil {
		return nil, err
	}
	resources, err := c.propfind(ctx, op, home, "1", body)
	if err != nil {
		return nil, err
	}

	page := &CollectionsPage{Collections: []Collection{}}
	seen := map[string]bool{}
	for i := range resources {
		segments, err := c.homeChild(op, resources[i].Href, home)
		if err != nil {
			return nil, err
		}
		if len(segments) == len(home) || c.Failure(&resources[i], op) != nil {
			continue
		}
		id := segments[len(segments)-1]
		kindOK := resources[i].Addressbook
		if calendars {
			kindOK = resources[i].Calendar
		}
		if !kindOK || !keep(id) || seen[id] {
			continue
		}
		seen[id] = true
		page.Collections = append(page.Collections, collectionOf(id, &resources[i], calendars))
	}
	sort.Slice(page.Collections, func(i, j int) bool { return page.Collections[i].ID < page.Collections[j].ID })
	page.Count = len(page.Collections)
	return page, nil
}

// homeChild parses a node of a home set answer: the home set itself or a direct child of it.
func (c *Client) homeChild(op, href string, home []string) ([]string, error) {
	segments, err := c.Server.Segments(op, href)
	if err != nil {
		return nil, err
	}
	if len(segments) < len(home) || !equalSegments(segments[:len(home)], home) || len(segments) > len(home)+1 {
		return nil, provider.InvalidResponse(op, c.Server.subject()+" answered with a node outside the discovered home set")
	}
	return segments, nil
}

func equalSegments(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}(?:[0-9A-Fa-f]{2})?$`)

// colorOf keeps only a hex color; every other value is dropped.
func colorOf(value string, calendars bool) string {
	if calendars && colorPattern.MatchString(value) {
		return value
	}
	return ""
}

// collectionOf builds one collection from the properties the server reported. Every property is optional:
// one that is absent or unreadable is left out, never guessed.
func collectionOf(id string, r *Resource, calendars bool) Collection {
	c := Collection{
		ID:                   id,
		Name:                 Clean(r.Text[KeyName], MaxNameLength),
		Description:          Clean(r.Text[KeyDescription], MaxDescriptionLength),
		Color:                colorOf(r.Text[KeyColor], calendars),
		CollectionProperties: CollectionPropertiesOf(r, calendars),
	}
	if calendars {
		c.Components = Names(r.Components, maxNameListed)
	}
	return c
}
