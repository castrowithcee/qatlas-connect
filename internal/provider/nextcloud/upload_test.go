package nextcloud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

func TestFilesCreateSetsTheFileTimesOnTheWritingRequest(t *testing.T) {
	previous := chunkSize
	chunkSize = 1 << 20
	defer func() { chunkSize = previous }()
	const given = `,"modified_at":"2026-11-15T10:00:00+01:00","created_at":"2026-11-14T09:00:00Z"`
	dir := t.TempDir()
	small, large := filepath.Join(dir, "small"), filepath.Join(dir, "large")
	for path, size := range map[string]int64{small: 1, large: maxPathUploadBytes + 1} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct{ source, times, writer string }{
		"inline":           {`"content_base64":"eA=="`, given, http.MethodPut},
		"local":            {`"local_path":` + strconv.Quote(small), given, http.MethodPut},
		"chunked":          {`"local_path":` + strconv.Quote(large), given, "MOVE"},
		"inline, no times": {`"content_base64":"eA=="`, "", http.MethodPut},
	} {
		t.Run(name, func(t *testing.T) {
			sent := map[string]http.Header{}
			serve(t, func(request *http.Request) (*http.Response, error) {
				if request.Header.Get("X-Oc-Mtime") != "" || request.Header.Get("X-Oc-Ctime") != "" {
					sent[request.Method] = request.Header.Clone()
				}
				if request.Method == "PROPFIND" {
					return status(http.StatusNotFound), nil
				}
				return status(http.StatusCreated), nil
			})
			red := &redact.Redactor{}
			if _, err := invokeFilesCreate(withFiles(context.Background()), localConnection(dir, ""), resolver(red), red,
				json.RawMessage(`{"path":"a.bin",`+tc.source+tc.times+`}`)); err != nil {
				t.Fatal(err)
			}
			if tc.times == "" {
				if len(sent) != 0 {
					t.Errorf("times were sent: %v", sent)
				}
				return
			}
			header := sent[tc.writer]
			if len(sent) != 1 || header.Get("X-Oc-Mtime") != "1794733200" || header.Get("X-Oc-Ctime") != "1794646800" {
				t.Errorf("times sent = %v", sent)
			}
		})
	}
}

func TestFilesCreateRefusesBadTimesBeforeAnyRequest(t *testing.T) {
	calls := serve(t, func(*http.Request) (*http.Response, error) {
		t.Error("the provider was contacted")
		return status(http.StatusInternalServerError), nil
	})
	red := &redact.Redactor{}
	for _, times := range []string{`"modified_at":"yesterday"`, `"modified_at":""`, `"created_at":"1970-01-01T00:00:00Z"`,
		`"created_at":"1794733200"`} {
		if _, err := invokeFilesCreate(withFiles(context.Background()), localConnection("", ""), resolver(red), red,
			json.RawMessage(`{"path":"a.txt","content_base64":"eA==",`+times+`}`)); !errors.As(err, new(*application.InvalidRequestError)) {
			t.Errorf("%s was accepted", times)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("requests = %d, want none", len(*calls))
	}
}
