package telegram

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// An album always disables the content type detection of a document, so no item takes that member.
const albumOmittedMember = "disable_content_type_detection"

var albumItemKinds = []string{kindPhoto, kindVideo, kindDocument, kindAudio}

// withAlbumDetails adds the members of an album item to the item schema and the items argument of d.
func withAlbumDetails(d capability.Descriptor) capability.Descriptor {
	var properties strings.Builder
	var names []string
	for _, o := range mediaDetailList {
		takes := func(kind string) bool { return slices.Contains(o.kinds, kind) }
		if o.name == albumOmittedMember || !slices.ContainsFunc(albumItemKinds, takes) {
			continue
		}
		properties.WriteString(`"` + o.name + `":` + o.schema + `,`)
		kinds := slices.DeleteFunc(slices.Clone(o.kinds), func(k string) bool { return !slices.Contains(albumItemKinds, k) })
		names = append(names, o.name+" ("+strings.Join(kinds, ", ")+")")
	}
	const items = `"items":{"type":"object","properties":{`
	d.InputSchema = json.RawMessage(strings.Replace(string(d.InputSchema), items, items+properties.String(), 1))
	d.Arguments = slices.Clone(d.Arguments)
	for i := range d.Arguments {
		if d.Arguments[i].Name == "items" {
			d.Arguments[i].Description += ". Further members per item, by its type: " + strings.Join(names, ", ") +
				"; thumbnail_local_path (JPEG under 200 kB, at most 320 pixels wide and high) only with local_path, " +
				"cover from exactly one of cover_local_path and cover_file_ref (a photo of the chat)"
		}
	}
	return d
}

// prepareAlbum checks the members of every item and prepares all files before the credential.
func prepareAlbum(ctx context.Context, resolved *config.Resolved, op, binding string, kinds []string,
	items []albumItem) (*preparedFiles, error) {
	sources := make([]mediaSource, len(items))
	files := make([]mediaFiles, len(items))
	for i, item := range items {
		if item.DisableContentTypeDetection {
			return nil, refuse(albumOmittedMember + " is always set in an album")
		}
		if err := checkDetails(kinds[i], item.mediaDetails, item.mediaFiles, item.LocalPath != nil); err != nil {
			return nil, err
		}
		sources[i], files[i] = item.mediaSource, item.mediaFiles
	}
	return prepareMedia(ctx, resolved, op, binding, slices.Clone(kinds), sources, files)
}

// loadAlbum is loadMedia with the members of each item.
func (c *Client) loadAlbum(ctx context.Context, op string, prepared *preparedFiles, items []albumItem) ([]mediaItem, error) {
	loaded, err := c.loadMedia(ctx, op, prepared)
	if err != nil {
		return nil, err
	}
	for i := range loaded {
		loaded[i].details = items[i].mediaDetails
	}
	return loaded, nil
}

// attachDetails sets the members of each item on media and returns the further file parts.
func attachDetails(media []inputMedia, items []mediaItem) []filePart {
	var files []filePart
	for i, item := range items {
		media[i].mediaDetails = item.details
		index := strconv.Itoa(i)
		if item.thumbnail != nil {
			part := "thumb" + index
			media[i].Thumbnail = "attach://" + part
			files = append(files, filePart{field: part, name: "thumb-" + strconv.Itoa(i+1) + ".jpg", data: item.thumbnail})
		}
		switch {
		case item.cover == nil:
		case item.cover.fileID != "":
			media[i].Cover = item.cover.fileID
		default:
			part := "cover" + index
			media[i].Cover = "attach://" + part
			files = append(files, filePart{field: part, name: item.cover.name, data: item.cover.data})
		}
	}
	return files
}
