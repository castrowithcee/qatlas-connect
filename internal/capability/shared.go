package capability

import (
	"sort"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// SharedProviderMetadata is ProviderMetadata without the copy, for reads on every tool of a search. Its
// slices and maps belong to the registry and are read by concurrent callers: a caller only reads them and
// lets none of them leave, not even as part of a result.
func (r *Registry) SharedProviderMetadata(id string) (config.ProviderMetadata, bool) {
	metadata, ok := r.metadata[id]
	return metadata, ok
}

// SharedDescriptors is All without the deep copies, under the rule of SharedProviderMetadata: an entry that
// leaves the caller is copied first, see Descriptor.Copy.
func (r *Registry) SharedDescriptors() []Descriptor {
	all := make([]Descriptor, 0, len(r.byID))
	for _, operation := range r.byID {
		all = append(all, operation.Descriptor)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all
}

// Copy returns a descriptor the caller owns, as All and Lookup answer it.
func (d Descriptor) Copy() Descriptor { return d.clone() }
