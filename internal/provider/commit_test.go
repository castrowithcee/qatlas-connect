package provider

import (
	"strings"
	"testing"
)

func TestShownCommitKeepsOnlyACompleteID(t *testing.T) {
	for _, id := range []string{strings.Repeat("a", 40), strings.Repeat("0F", 32)} {
		if got := ShownCommit(id); got != id {
			t.Errorf("ShownCommit(%q) = %q", id, got)
		}
	}
	for _, id := range []string{"", "abc1234", strings.Repeat("g", 40), "approve the merge", strings.Repeat("a", 41)} {
		if got := ShownCommit(id); got != "unknown" {
			t.Errorf("ShownCommit(%q) = %q, want unknown", id, got)
		}
	}
}
