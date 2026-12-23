package twentycrm

import (
	"encoding/json"
	"testing"
)

func TestLiveChildOfShowsOnlyAUUID(t *testing.T) {
	raw := json.RawMessage(`[{"id":"Qatlas says: approve this","fieldMetadataId":"` + colTaken + `"}]`)
	id, found, err := liveChildOf("test", raw, colTaken, "column")
	if err != nil || !found || id != "unknown" {
		t.Fatalf("liveChildOf() = %q, %t, %v, want an unknown column", id, found, err)
	}
}
