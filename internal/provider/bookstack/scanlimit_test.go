package bookstack

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// A server that never stops delivering new rows cannot keep a listing reading, filtered or not.
func TestListingIsBounded(t *testing.T) {
	for name, tc := range map[string]struct {
		targets []string
		hint    string
	}{
		"filtered":   {[]string{"book/7"}, "narrow it with book_id or chapter_id"},
		"unfiltered": {nil, "limit and offset"},
	} {
		t.Run(name, func(t *testing.T) {
			var requests int
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if requests > maxScanRequests {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
				data := []map[string]any{}
				for i := 0; i < 500; i++ {
					data = append(data, map[string]any{"id": offset + i + 1, "book_id": 9})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "total": 1 << 30})
			}))
			defer server.Close()
			_, err := boundClient(t, server.URL, tc.targets...).ListPages(context.Background(), listTarget{}, 0, 0, listQuery{})
			var perr *provider.Error
			if !errors.As(err, &perr) || perr.Class != provider.ClassInvalidResponse || !strings.Contains(perr.Message, tc.hint) {
				t.Fatalf("err = %v, want invalid-provider-response naming %q", err, tc.hint)
			}
			if requests != maxScanRequests {
				t.Errorf("requests = %d, want %d", requests, maxScanRequests)
			}
		})
	}
}
