package application

import (
	"strings"
	"testing"
)

// The grouped answers have marshalers of their own, which an outer encoder does not reach into.
func TestGroupedAnswersKeepHTMLCharactersReadable(t *testing.T) {
	groups := []ToolGroupHit{{Group: "a&<b>"}}
	for _, answer := range []any{SearchResponse{Groups: groups}, ToolsResponse{Groups: groups}} {
		encoded, err := EncodeJSON(answer)
		if err != nil || !strings.Contains(string(encoded), "a&<b>") {
			t.Errorf("EncodeJSON(%T) = %s, %v", answer, encoded, err)
		}
	}
}
