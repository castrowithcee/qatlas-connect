package imapsmtp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/emersion/go-imap/v2"
)

const (
	// maxFolders bounds one folder listing; a mailbox with more is reported as truncated.
	maxFolders       = 500
	maxAttributes    = 16
	maxAttributeText = 32
)

// maxStatusFolders bounds the STATUS requests of a listing on a server without LIST-STATUS.
const maxStatusFolders = 50

// Folder is one folder of the bound mailbox.
type Folder struct {
	Name       string   `json:"name"`
	Delimiter  string   `json:"delimiter,omitempty"`
	Attributes []string `json:"attributes,omitempty"`
	Messages   *uint32  `json:"messages,omitempty"` // only with Variant.ManageFolders
}

// FoldersPage is the folder listing of the bound mailbox.
type FoldersPage struct {
	Folders   []Folder `json:"folders"`
	Count     int      `json:"count"`
	Truncated bool     `json:"truncated"`
}

func (s *Service) InvokeFoldersList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, _ json.RawMessage) (any, error) {
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.ListFolders(ctx)
}

// InvokeFoldersListCounted is InvokeFoldersList with the number of messages of each folder.
func (s *Service) InvokeFoldersListCounted(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, _ json.RawMessage) (any, error) {
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.listFolders(ctx, true)
}

// ListFolders runs IMAP LIST and keeps only folders the connection's scope allows. With a folder allow-list
// each listed name is asked for by itself and then its subfolders, so no other folder name is requested from
// the server; every answer is filtered locally again.
func (c *Client) ListFolders(ctx context.Context) (*FoldersPage, error) {
	return c.listFolders(ctx, false)
}

func (c *Client) listFolders(ctx context.Context, counted bool) (*FoldersPage, error) {
	const op = "list folders"
	conn, err := c.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()

	var options *imap.ListOptions
	if counted && conn.client.Caps().Has(imap.CapListStatus) {
		options = &imap.ListOptions{ReturnStatus: &imap.StatusOptions{NumMessages: true}}
	}
	all, err := c.listScope(conn, op, options)
	if err != nil {
		return nil, err
	}
	byName := c.visibleFolders(all)
	if c.scope.hasFolderExcludes() {
		refreshChildren(byName)
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)
	page := &FoldersPage{Folders: make([]Folder, 0, len(names))}
	for _, name := range names {
		if len(page.Folders) >= maxFolders {
			page.Truncated = true
			break
		}
		page.Folders = append(page.Folders, byName[name])
	}
	page.Count = len(page.Folders)
	if counted && options == nil {
		if err := c.countFolders(conn, op, page.Folders); err != nil {
			return nil, err
		}
	}
	return page, nil
}

// countFolders asks STATUS for the first selectable folders. A folder the server does not count stays without.
func (c *Client) countFolders(conn *session, op string, folders []Folder) error {
	asked := 0
	for i, folder := range folders {
		if asked >= maxStatusFolders {
			break
		}
		if slices.ContainsFunc(folder.Attributes, func(attr string) bool {
			return strings.EqualFold(attr, string(imap.MailboxAttrNoSelect))
		}) {
			continue
		}
		asked++
		status, err := conn.client.Status(folder.Name, &imap.StatusOptions{NumMessages: true}).Wait()
		var refused *imap.Error
		if errors.As(err, &refused) && refused.Type == imap.StatusResponseTypeNo {
			continue
		}
		if err != nil {
			return c.service.failure(op, err)
		}
		folders[i].Messages = status.NumMessages
	}
	return nil
}

// listScope asks the server for every folder, or for each folder target and its subfolders.
func (c *Client) listScope(conn *session, op string, options *imap.ListOptions) ([]*imap.ListData, error) {
	patterns := []string{"*"}
	if !c.scope.unrestricted() {
		patterns = append(slices.Clone(c.scope.folders), c.scope.children...)
	}
	collect := func(pattern string) ([]*imap.ListData, error) {
		listed, err := conn.client.List("", pattern, options).Collect()
		if err != nil {
			return nil, c.service.failure(op, err)
		}
		return listed, nil
	}
	var all []*imap.ListData
	for _, pattern := range patterns {
		listed, err := collect(pattern)
		if err != nil {
			return nil, err
		}
		all = append(all, listed...)
		if pattern == "*" {
			continue
		}
		// Both folder forms reach the subfolders of PATH, asked for with the delimiter PATH itself reports. A
		// folder without one (flat hierarchy) has no subfolders to ask for.
		for _, data := range listed {
			if normalizeFolder(data.Mailbox) == pattern && data.Delim != 0 {
				sub, err := collect(pattern + string(data.Delim) + "*")
				if err != nil {
					return nil, err
				}
				all = append(all, sub...)
			}
		}
	}
	return all, nil
}

// visibleFolders keeps the listed folders the scope admits, by name.
func (c *Client) visibleFolders(all []*imap.ListData) map[string]Folder {
	byName := map[string]Folder{}
	for _, data := range all {
		name := normalizeFolder(data.Mailbox)
		// A folder this provider could not open again is never listed: its name must be a literal one,
		// and the connection's scope must admit it with the delimiter of its own LIST answer.
		if !validFolderName(name) || !c.scope.allowsFolderDelim(name, string(data.Delim)) {
			continue
		}
		folder := Folder{Name: name}
		if data.Status != nil {
			folder.Messages = data.Status.NumMessages
		}
		if data.Delim != 0 {
			folder.Delimiter = clean(string(data.Delim), 1)
		}
		for i, attr := range data.Attrs {
			if i >= maxAttributes {
				break
			}
			folder.Attributes = append(folder.Attributes, clean(string(attr), maxAttributeText))
		}
		byName[name] = folder
	}
	return byName
}

// refreshChildren decides \HasChildren and \HasNoChildren again from the folders that stay visible, so an
// attribute never tells that a hidden subfolder exists (RFC 9051 section 7.3.1: the flag reports the
// children the listing can show). A folder the server gave neither attribute keeps its attributes.
func refreshChildren(byName map[string]Folder) {
	hasChildren, hasNoChildren := string(imap.MailboxAttrHasChildren), string(imap.MailboxAttrHasNoChildren)
	for name, folder := range byName {
		at := slices.IndexFunc(folder.Attributes, func(attr string) bool {
			return strings.EqualFold(attr, hasChildren) || strings.EqualFold(attr, hasNoChildren)
		})
		if at < 0 {
			continue
		}
		visible := false
		if folder.Delimiter != "" {
			for other := range byName {
				if strings.HasPrefix(other, name+folder.Delimiter) {
					visible = true
					break
				}
			}
		}
		attrs := slices.Clone(folder.Attributes)
		attrs[at] = hasNoChildren
		if visible {
			attrs[at] = hasChildren
		}
		folder.Attributes = attrs
		byName[name] = folder
	}
}
