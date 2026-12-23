package telegram

import (
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const linkPreviewSchema = `{"type":"object","properties":{"url":{"type":"string","minLength":1,"maxLength":2048},` +
	`"prefer_small_media":{"type":"boolean"},"prefer_large_media":{"type":"boolean"},` +
	`"show_above_text":{"type":"boolean"}},"additionalProperties":false}`

const linkPreviewArgument = "Object with url (http or https link to preview instead of the first link in the " +
	"text), prefer_small_media or prefer_large_media (not both, each needs url) and show_above_text; not with " +
	"disable_link_preview"

// linkPreview holds the members of LinkPreviewOptions a caller chooses besides disabling the preview.
type linkPreview struct {
	URL              string `json:"url,omitempty"`
	PreferSmallMedia bool   `json:"prefer_small_media,omitempty"`
	PreferLargeMedia bool   `json:"prefer_large_media,omitempty"`
	ShowAboveText    bool   `json:"show_above_text,omitempty"`
}

type linkPreviewOptions struct {
	IsDisabled bool `json:"is_disabled,omitempty"`
	linkPreview
}

// checkLinkPreview checks the preview of one message text without any credential.
func checkLinkPreview(disabled bool, p *linkPreview) error {
	var problem string
	switch {
	case p == nil:
	case disabled:
		problem = "disable_link_preview and link_preview_options cannot be combined"
	// Telegram only ever stores the address; Qatlas never fetches it.
	case p.URL != "" && !validLink(p.URL, "http", "https"):
		problem = "the link preview url must be a plain http:// or https:// link"
	case p.PreferSmallMedia && p.PreferLargeMedia:
		problem = "prefer_small_media and prefer_large_media cannot be combined"
	case p.URL == "" && (p.PreferSmallMedia || p.PreferLargeMedia):
		problem = "prefer_small_media and prefer_large_media need the url"
	}
	if problem == "" {
		return nil
	}
	return &provider.InvalidRequestError{Message: problem}
}

// previewOptions is the link_preview_options of a request, or nil when it asks for nothing.
func previewOptions(disabled bool, p *linkPreview) *linkPreviewOptions {
	out := linkPreviewOptions{IsDisabled: disabled}
	if p != nil {
		out.linkPreview = *p
	}
	if out == (linkPreviewOptions{}) {
		return nil
	}
	return &out
}

// withLinkPreview adds link_preview_options to the input schema and arguments of d.
func withLinkPreview(d capability.Descriptor) capability.Descriptor {
	d.InputSchema = addProperties(d.InputSchema, `"link_preview_options":`+linkPreviewSchema+`,`)
	d.Arguments = slices.Concat(d.Arguments,
		[]capability.Argument{{Name: "link_preview_options", Description: linkPreviewArgument}})
	return d
}
