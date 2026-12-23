package config

// sharedProviderCatalog is a catalog that also answers without copying.
type sharedProviderCatalog interface {
	SharedProviderMetadata(string) (ProviderMetadata, bool)
}

// sharedMetadata is ProviderMetadata without the copy where the catalog allows it. The result is shared
// with the catalog and every concurrent caller: only read it, and let none of its slices or maps leave the
// caller, not even as part of a result.
func (c *Config) sharedMetadata(provider string) ProviderMetadata {
	catalog := c.providerCatalog()
	if shared, ok := catalog.(sharedProviderCatalog); ok {
		metadata, _ := shared.SharedProviderMetadata(provider)
		return metadata
	}
	metadata, _ := catalog.ProviderMetadata(provider)
	return metadata
}
