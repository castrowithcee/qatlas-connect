package telegram

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func TestAlbumItemMembersReachTheRequest(t *testing.T) {
	e := newMediaEnv(t)
	e.answer = func(*http.Request) (*http.Response, error) {
		return response(200, `{"ok":true,"result":[{"message_id":7,"date":1,"video":{"file_id":"V"}},`+
			`{"message_id":8,"date":1,"photo":[{"file_id":"P"}]}]}`), nil
	}
	_, err := e.run(t, "mediagroups", map[string]any{"type": "video", "items": []map[string]any{
		{"local_path": e.write(t, "a.mp4", 3), "has_spoiler": true, "duration": 2, "width": 3, "height": 4,
			"start_timestamp": 1, "supports_streaming": true, "show_caption_above_media": true,
			"thumbnail_local_path": writeJPEG(t, e, "t.jpg", 8), "cover_local_path": writeJPEG(t, e, "c.jpg", 8)},
		{"type": "photo", "file_ref": e.ref(mediaChat, "PH"), "has_spoiler": true},
	}})
	if err != nil || len(e.requests) != 1 {
		t.Fatalf("%v, %d requests", err, len(e.requests))
	}
	body := string(e.requests[0].body)
	for _, want := range []string{`{"type":"video","media":"attach://file0","has_spoiler":true,` +
		`"show_caption_above_media":true,"duration":2,"width":3,"height":4,"start_timestamp":1,` +
		`"supports_streaming":true,"thumbnail":"attach://thumb0","cover":"attach://cover0"}`,
		`{"type":"photo","media":"PH","has_spoiler":true}`, `name="thumb0"; filename="thumb-1.jpg"`,
		`name="cover0"; filename="file-3.jpg"`, `name="file0"; filename="file-1.mp4"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
}

func TestAlbumItemMembersRefusedBeforeSecretAndIO(t *testing.T) {
	ref := `"file_ref":"` + signRef(testToken, refFile, "-1001", "DOC") + `"`
	for name, item := range map[string]string{
		"spoiler on a document":  `"has_spoiler":true`,
		"detection in an album":  `"disable_content_type_detection":true`,
		"thumbnail by reference": `"thumbnail_local_path":"/x/t.jpg"`,
		"cover on a document":    `"cover_file_ref":"x"`,
	} {
		args := `{"type":"document","items":[{` + ref + `,` + item + `},{` + ref + `}]}`
		_, err, record := runSend(t, "media-groups.send", args, sentAnswer, "-1001")
		var refused *provider.InvalidRequestError
		if !errors.As(err, &refused) || record.lookups != 0 || len(record.calls) != 0 {
			t.Errorf("%s: %v, %d lookups, %d calls", name, err, record.lookups, len(record.calls))
		}
	}
}
