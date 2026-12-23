package telegram

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// transferDetails are the members only one of the two transfer tools or one of their two methods takes, spelled
// as arguments and on the wire alike.
type transferDetails struct {
	// VideoStartTimestamp is a pointer: 0 overrides the start of the original.
	VideoStartTimestamp *int64 `json:"video_start_timestamp,omitempty"`
}

// copyDetails are the members only copying has.
type copyDetails struct {
	ShowCaptionAboveMedia bool `json:"show_caption_above_media,omitempty"`
	RemoveCaption         bool `json:"remove_caption,omitempty"`
}

var transferDetailList = []struct {
	name, schema, usage string
	copyOnly            bool
}{
	{"video_start_timestamp", `{"type":"integer","minimum":0}`,
		"New start second of the video of a single message", false},
	{"show_caption_above_media", `{"type":"boolean"}`,
		"Show the new caption above the media; needs caption", true},
	{"remove_caption", `{"type":"boolean"}`, "Copy without the captions; only with message_ids", true},
}

// withTransferDetails adds the members to the input schema and arguments of d.
func withTransferDetails(isCopy bool, d capability.Descriptor) capability.Descriptor {
	var properties strings.Builder
	var arguments []capability.Argument
	for _, o := range transferDetailList {
		if o.copyOnly && !isCopy {
			continue
		}
		properties.WriteString(`"` + o.name + `":` + o.schema + `,`)
		arguments = append(arguments, capability.Argument{Name: o.name, Description: o.usage})
	}
	d.InputSchema = addProperties(d.InputSchema, properties.String())
	d.Arguments = slices.Concat(d.Arguments, arguments)
	return d
}

func (d transferDetails) negativeStart() bool {
	return d.VideoStartTimestamp != nil && *d.VideoStartTimestamp < 0
}

func (o CopyOptions) validateDetails() error {
	switch {
	case o.ShowCaptionAboveMedia && o.Caption == nil:
		return refuse("show_caption_above_media needs a caption")
	case o.RemoveCaption && len(o.MessageIDs) == 0:
		return refuse("remove_caption is accepted only with message_ids")
	}
	return nil
}
