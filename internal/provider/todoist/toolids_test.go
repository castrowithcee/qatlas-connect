package todoist

import (
	"testing"
)

func TestRegistryHoldsEveryTool(t *testing.T) {
	if got := len(registry(t).Provider(Provider)); got != 39 {
		t.Errorf("registry holds %d tools, want 39", got)
	}
}
