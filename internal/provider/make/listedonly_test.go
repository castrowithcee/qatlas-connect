package makeapi

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// Answers that may carry a way to access something are offered only through a tools list.
func TestAccessValueToolsNeedAToolsList(t *testing.T) {
	cfg := coreConfig()
	core := application.New(registry(t), cfg, resolver(nil, nil), nil)
	metadata, _ := registry(t).ProviderMetadata(Provider)
	for _, c := range []struct {
		tool       capability.Descriptor
		byEffects  string
		byToolName string
	}{
		{credentialRequestsCreate, "open", "credentialcreate"},
		{teamVariablesList, "open", "teamvariableslist"},
		{organizationVariablesList, "orgmode", "orgvariableslist"},
	} {
		if !c.tool.RequiresToolAllowList {
			t.Errorf("%s must require a tools list", c.tool.ID)
		}
		for _, profile := range metadata.Profiles {
			if slices.Contains(profile.Tools, c.tool.ID) {
				t.Errorf("profile %s holds the listed-only %s", profile.ID, c.tool.ID)
			}
		}
		for connection, want := range map[string]bool{c.byEffects: false, c.byToolName: true} {
			_, err := core.Describe(application.DescribeRequest{Operation: c.tool.ID, Connection: connection})
			if (err == nil) != want {
				t.Errorf("%s on %s: offered = %v, want %v (%v)", c.tool.ID, connection, err == nil, want, err)
			}
		}
	}
}
