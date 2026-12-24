package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"image/jpeg"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
)

const (
	// kindCover is the cover image of a video, a second file of its send.
	kindCover = "cover"
	// The Bot API bounds of a thumbnail: JPEG, less than 200 kB, at most 320 pixels per side.
	maxThumbnailBytes, maxThumbnailSide = 200_000, 320
	maxTrackTextRunes                   = 256
)

// mediaDetails are the members of one medium, spelled as arguments and on the wire alike.
type mediaDetails struct {
	HasSpoiler                  bool   `json:"has_spoiler,omitempty"`
	ShowCaptionAboveMedia       bool   `json:"show_caption_above_media,omitempty"`
	Duration                    int64  `json:"duration,omitempty"`
	Width                       int64  `json:"width,omitempty"`
	Height                      int64  `json:"height,omitempty"`
	Length                      int64  `json:"length,omitempty"`
	Performer                   string `json:"performer,omitempty"`
	Title                       string `json:"title,omitempty"`
	DisableContentTypeDetection bool   `json:"disable_content_type_detection,omitempty"`
	StartTimestamp              int64  `json:"start_timestamp,omitempty"`
	SupportsStreaming           bool   `json:"supports_streaming,omitempty"`
}

// mediaFiles are the further files of one medium.
type mediaFiles struct {
	ThumbnailLocalPath *string `json:"thumbnail_local_path,omitempty"`
	CoverLocalPath     *string `json:"cover_local_path,omitempty"`
	CoverFileRef       string  `json:"cover_file_ref,omitempty"`
}

var (
	spoilerKinds   = []string{kindPhoto, kindVideo, kindAnimation, kindLivePhoto}
	timedKinds     = []string{kindVideo, kindAnimation, kindVideoNote, kindAudio, kindVoice}
	sizedKinds     = []string{kindVideo, kindAnimation}
	thumbnailKinds = []string{kindVideo, kindAnimation, kindVideoNote, kindAudio, kindDocument}
)

const positiveSchema = `{"type":"integer","minimum":1}`

// mediaDetailList says which kinds take which member, with its schema and description.
var mediaDetailList = []struct {
	name, schema, usage string
	kinds               []string
}{
	{"has_spoiler", `{"type":"boolean"}`, "Cover the medium with a spoiler animation", spoilerKinds},
	{"show_caption_above_media", `{"type":"boolean"}`, "Show the caption above the medium", spoilerKinds},
	{"duration", positiveSchema, "Duration in seconds", timedKinds},
	{"width", positiveSchema, "Width in pixels", sizedKinds},
	{"height", positiveSchema, "Height in pixels", sizedKinds},
	{"length", positiveSchema, "Width and height of the video note, its diameter", []string{kindVideoNote}},
	{"performer", `{"type":"string","minLength":1,"maxLength":256}`, "Performer of the track", []string{kindAudio}},
	{"title", `{"type":"string","minLength":1,"maxLength":256}`, "Name of the track", []string{kindAudio}},
	{"disable_content_type_detection", `{"type":"boolean"}`,
		"Disable the server-side detection of the content type; only for a local_path", []string{kindDocument}},
	{"start_timestamp", positiveSchema, "Second at which the video starts in the message", []string{kindVideo}},
	{"supports_streaming", `{"type":"boolean"}`, "The video is suitable for streaming", []string{kindVideo}},
	{"thumbnail_local_path", localfile.LocalPathSchema, "Local thumbnail in a directory the connection releases " +
		"for reading: JPEG, under 200 kB, at most 320 pixels wide and high; only for a local_path", thumbnailKinds},
	{"cover_local_path", localfile.LocalPathSchema, "Local cover image of the video in a directory the connection " +
		"releases for reading, up to 10 MB; instead of cover_file_ref", []string{kindVideo}},
	{"cover_file_ref", fileRefSchema, "Signed file reference of a photo of the selected chat as cover of the video; " +
		"instead of cover_local_path", []string{kindVideo}},
}

// withMediaDetails adds the members the kind takes to the input schema and arguments of d.
func withMediaDetails(kind string, d capability.Descriptor) capability.Descriptor {
	var properties strings.Builder
	var arguments []capability.Argument
	for _, o := range mediaDetailList {
		if !slices.Contains(o.kinds, kind) {
			continue
		}
		properties.WriteString(`"` + o.name + `":` + o.schema + `,`)
		arguments = append(arguments, capability.Argument{Name: o.name, Description: o.usage})
	}
	d.InputSchema = addProperties(d.InputSchema, properties.String())
	d.Arguments = slices.Concat(d.Arguments, arguments)
	return d
}

// setMembers are the set members of a struct with omitempty tags only, by name.
func setMembers(v any) map[string]json.RawMessage {
	// Every value is a plain struct, which always encodes.
	encoded, _ := json.Marshal(v)
	var members map[string]json.RawMessage
	_ = json.Unmarshal(encoded, &members)
	return members
}

// checkDetails refuses, before the credential, what the Bot API would refuse or ignore for this medium. uploaded says
// whether the medium itself is a local file.
func checkDetails(kind string, d mediaDetails, f mediaFiles, uploaded bool) error {
	set := setMembers(struct {
		mediaDetails
		mediaFiles
	}{d, f})
	for _, o := range mediaDetailList {
		if _, ok := set[o.name]; ok && !slices.Contains(o.kinds, kind) {
			return refuse(o.name + " is not accepted for this kind of media")
		}
	}
	switch {
	case min(d.Duration, d.Width, d.Height, d.Length, d.StartTimestamp) < 0:
		return refuse("durations, sizes, and timestamps must not be negative")
	case badTrackText(d.Performer) || badTrackText(d.Title):
		return refuse("performer and title must be at most 256 characters")
	case !uploaded && (f.ThumbnailLocalPath != nil || d.DisableContentTypeDetection):
		return refuse("thumbnail_local_path and disable_content_type_detection need a local_path: " +
			"Telegram ignores them for a file_ref")
	}
	return nil
}

func badTrackText(s string) bool {
	return !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxTrackTextRunes
}

// preparedFiles are media and their further files that passed every check before the credential.
type preparedFiles struct {
	sources    []preparedSource
	count      int
	thumbnails [][]byte
	covers     []int // index of the cover in sources, or 0 for none
}

// prepareMedia is prepareSources for media with further files: files[i] belongs to sources[i]. Covers count
// against the size limits like every upload, and so do thumbnails.
func prepareMedia(ctx context.Context, resolved *config.Resolved, op, binding string, kinds []string,
	sources []mediaSource, files []mediaFiles) (*preparedFiles, error) {
	out := &preparedFiles{count: len(sources), thumbnails: make([][]byte, len(sources)), covers: make([]int, len(sources))}
	for i, f := range files {
		if f.CoverLocalPath == nil && f.CoverFileRef == "" {
			continue
		}
		out.covers[i] = len(sources)
		kinds = append(kinds, kindCover)
		sources = append(sources, mediaSource{LocalPath: f.CoverLocalPath, FileRef: f.CoverFileRef})
	}
	prepared, err := prepareSources(ctx, resolved, op, binding, kinds, sources)
	if err != nil {
		return nil, err
	}
	out.sources = prepared
	var total int64
	for _, p := range prepared {
		if p.local != nil {
			total += p.local.FileSize()
		}
	}
	for i, f := range files {
		if f.ThumbnailLocalPath == nil {
			continue
		}
		data, err := readThumbnail(ctx, resolved, *f.ThumbnailLocalPath)
		if total += int64(len(data)); err == nil && total > maxUploadBytes {
			err = refuse("a file is larger than Telegram accepts for this kind of upload")
		}
		if err != nil {
			closeUploads(prepared)
			return nil, err
		}
		out.thumbnails[i] = data
	}
	return out, nil
}

// readThumbnail reads a thumbnail Telegram will use; it silently ignores any other.
func readThumbnail(ctx context.Context, resolved *config.Resolved, path string) ([]byte, error) {
	upload, err := localfile.OpenUpload(ctx, resolved, path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = upload.Close() }()
	refused := refuse("a thumbnail must be a JPEG under 200 kB, at most 320 pixels wide and high")
	ext := strings.ToLower(filepath.Ext(upload.FileName()))
	if (ext != ".jpg" && ext != ".jpeg") || upload.FileSize() >= maxThumbnailBytes {
		return nil, refused
	}
	data, err := io.ReadAll(upload)
	if err != nil {
		return nil, err
	}
	image, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || image.Width > maxThumbnailSide || image.Height > maxThumbnailSide {
		return nil, refused
	}
	return data, nil
}

// loadMedia is load for prepared media: each item carries its thumbnail and cover.
func (c *Client) loadMedia(ctx context.Context, op string, p *preparedFiles) ([]mediaItem, error) {
	all, err := c.load(ctx, op, p.sources)
	if err != nil {
		return nil, err
	}
	for i := range p.count {
		all[i].thumbnail = p.thumbnails[i]
		if p.covers[i] != 0 {
			all[i].cover = &all[p.covers[i]]
		}
	}
	return all[:p.count], nil
}

// detailFields are the set members as form fields, with a text as it is and everything else as JSON.
func (d mediaDetails) detailFields() []field {
	members := setMembers(d)
	var out []field
	for _, name := range slices.Sorted(maps.Keys(members)) {
		value := string(members[name])
		var text string
		if json.Unmarshal(members[name], &text) == nil {
			value = text
		}
		out = append(out, field{name, value})
	}
	return out
}

// singleBody is the JSON request of a medium sent by reference with no file to upload.
func (c *Client) singleBody(name string, item mediaItem, o mediaOptions, extras wireExtras) map[string]any {
	body := map[string]any{"chat_id": c.target, name: item.fileID}
	o.addTo(body)
	extras.addTo(body)
	for member, value := range setMembers(o.mediaDetails) {
		body[member] = value
	}
	if item.cover != nil {
		body["cover"] = item.cover.fileID
	}
	return body
}

// needsUpload reports whether the request of a single medium carries file content.
func (m mediaItem) needsUpload() bool {
	return m.fileID == "" || m.thumbnail != nil || (m.cover != nil && m.cover.fileID == "")
}

// uploadSingle is the one multipart request of a single medium.
func (c *Client) uploadSingle(ctx context.Context, s spec, name string, item mediaItem, o mediaOptions,
	extras wireExtras) (json.RawMessage, error) {
	fields := append(c.commonFields(o), extras.members()...)
	fields = append(append(fields, o.captionFields()...), o.detailFields()...)
	var files []filePart
	if item.fileID != "" {
		fields = append(fields, field{name, item.fileID})
	} else {
		files = append(files, filePart{field: name, name: item.name, data: item.data})
	}
	if item.thumbnail != nil {
		files = append(files, filePart{field: "thumbnail", name: "thumb.jpg", data: item.thumbnail})
	}
	switch {
	case item.cover == nil:
	case item.cover.fileID != "":
		fields = append(fields, field{"cover", item.cover.fileID})
	default:
		fields = append(fields, field{"cover", "attach://coverfile"})
		files = append(files, filePart{field: "coverfile", name: item.cover.name, data: item.cover.data})
	}
	return c.withUploadTimeout().callMultipart(ctx, s, fields, files)
}
