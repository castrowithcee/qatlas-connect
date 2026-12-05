package capability

import (
	"fmt"
	"sort"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// checkGroups verifies that a provider with groups sorts every staged tool into a declared group and that a
// provider without groups leaves every staged tool ungrouped. Tools of earlier calls passed the same check
// against the same metadata.
func (r *Registry) checkGroups(provider string, staged []Operation) error {
	metadata := r.metadata[provider]
	known := map[string]bool{}
	for _, group := range metadata.Groups {
		known[group.ID] = true
	}
	descriptors := make([]Descriptor, 0, len(staged))
	for _, operation := range staged {
		descriptors = append(descriptors, operation.Descriptor)
	}
	sort.Slice(descriptors, func(i, j int) bool { return descriptors[i].ID < descriptors[j].ID })
	for _, descriptor := range descriptors {
		switch {
		case len(metadata.Groups) == 0 && descriptor.Group != "":
			return fmt.Errorf("provider %q tool %q has group %q but the provider declares no groups",
				provider, descriptor.ID, descriptor.Group)
		case len(metadata.Groups) == 0:
		case descriptor.Group == "":
			return fmt.Errorf("provider %q tool %q has no group", provider, descriptor.ID)
		default:
			if !known[descriptor.Group] {
				return fmt.Errorf("provider %q tool %q has unknown group %q", provider, descriptor.ID, descriptor.Group)
			}
		}
	}
	return nil
}

// providerTools lists the configuration view of a provider's operations sorted by ID, appended to tools,
// and which local file access they need. Providers register one operation per call, so this reads the
// descriptors in place: a deep copy of each would make registration quadratic in the size of a provider.
func providerTools(descriptors map[string]Descriptor, tools []config.ToolMetadata) ([]config.ToolMetadata, config.LocalFilesSupport) {
	ids := make([]string, 0, len(descriptors))
	for id := range descriptors {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var localFiles config.LocalFilesSupport
	for _, id := range ids {
		descriptor := descriptors[id]
		tools = append(tools, descriptor.Tool())
		switch descriptor.LocalFiles {
		case config.LocalFilesRead:
			localFiles.Read = true
		case config.LocalFilesWrite:
			localFiles.Write = true
		}
	}
	return tools, localFiles
}
