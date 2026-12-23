package telegram

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// writeJPEG puts a JPEG of the given size into the released directory of e.
func writeJPEG(t *testing.T, e *mediaEnv, name string, side int) string {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, side, side)), nil); err != nil {
		t.Fatal(err)
	}
	path := e.write(t, name, 1)
	if err := os.WriteFile(filepath.Clean(path), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMediaDetailsInAMultipartRequest(t *testing.T) {
	e := newMediaEnv(t)
	_, err := e.run(t, kindVideo, map[string]any{"local_path": e.write(t, "v.mp4", 3), "has_spoiler": true,
		"show_caption_above_media": true, "duration": 4, "width": 5, "height": 6, "start_timestamp": 2,
		"supports_streaming": true, "thumbnail_local_path": writeJPEG(t, e, "t.jpg", 320),
		"cover_local_path": writeJPEG(t, e, "c.jpg", 400)})
	if err != nil || len(e.requests) != 1 {
		t.Fatalf("%v, %d requests", err, len(e.requests))
	}
	body := string(e.requests[0].body)
	for _, want := range []string{"name=\"has_spoiler\"\r\n\r\ntrue\r\n", "name=\"show_caption_above_media\"\r\n\r\ntrue",
		"name=\"duration\"\r\n\r\n4\r\n", "name=\"width\"\r\n\r\n5\r\n", "name=\"height\"\r\n\r\n6\r\n",
		"name=\"start_timestamp\"\r\n\r\n2\r\n", "name=\"supports_streaming\"\r\n\r\ntrue",
		`name="video"; filename="file-1.mp4"`, `name="thumbnail"; filename="thumb.jpg"`,
		"name=\"cover\"\r\n\r\nattach://coverfile\r\n", `name="coverfile"; filename="file-2.jpg"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
}

func TestMediaDetailsByReference(t *testing.T) {
	ref := func(id string) string { return `"` + signRef(testToken, refFile, "-1001", id) + `"` }
	for tool, c := range map[string]struct{ args, want string }{
		"videos.send":      {`{"file_ref":` + ref("V") + `,"cover_file_ref":` + ref("P") + `,"has_spoiler":true}`, `"cover":"P"`},
		"audio.send":       {`{"file_ref":` + ref("A") + `,"performer":"a b","title":"t","duration":3}`, `"performer":"a b","title":"t"`},
		"video-notes.send": {`{"file_ref":` + ref("N") + `,"length":240}`, `"length":240`},
	} {
		_, err, record := runSend(t, tool, c.args, sentAnswer, "-1001")
		if err != nil || len(record.calls) != 1 || !strings.Contains(record.calls[0].body, c.want) {
			t.Errorf("%s: %v %v", tool, err, record.calls)
		}
	}
}

func TestMediaDetailsRefusedBeforeSecretAndIO(t *testing.T) {
	ref := `"file_ref":"` + signRef(testToken, refFile, "-1001", "DOC") + `"`
	for name, c := range map[string]struct{ tool, args string }{
		"thumbnail with reference": {"videos.send", `{` + ref + `,"thumbnail_local_path":"/x/t.jpg"}`},
		"detection with reference": {"documents.send", `{` + ref + `,"disable_content_type_detection":true}`},
		"cover on another kind":    {"animations.send", `{` + ref + `,"cover_file_ref":"x"}`},
		"performer on a voice":     {"voice.send", `{` + ref + `,"performer":"p"}`},
		"negative duration":        {"audio.send", `{` + ref + `,"duration":-1}`},
		"two cover sources":        {"videos.send", `{` + ref + `,"cover_file_ref":"x","cover_local_path":"/x/c.jpg"}`},
	} {
		_, err, record := runSend(t, c.tool, c.args, sentAnswer, "-1001")
		var refused *provider.InvalidRequestError
		if !(errors.As(err, &refused) || name == "two cover sources" && err != nil) || record.lookups != 0 || len(record.calls) != 0 {
			t.Errorf("%s: %v, %d lookups, %d calls", name, err, record.lookups, len(record.calls))
		}
	}
	e := newMediaEnv(t)
	for name, thumbnail := range map[string]string{"wide": writeJPEG(t, e, "w.jpg", 321),
		"not a jpeg": e.write(t, "n.jpg", 9), "large": e.write(t, "l.jpg", maxThumbnailBytes),
		"outside": "/etc/hostname"} {
		_, err := e.run(t, kindVideo, map[string]any{"local_path": e.write(t, "v.mp4", 3), "thumbnail_local_path": thumbnail})
		if err == nil || e.lookups != 0 || len(e.requests) != 0 {
			t.Errorf("%s: %v, %d lookups, %d requests", name, err, e.lookups, len(e.requests))
		}
	}
}
