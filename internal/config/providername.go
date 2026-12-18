package config

// NameIn is the name of a provider in the language of the editor.
func (m ProviderMetadata) NameIn(german bool) string {
	if german && m.NameDE != "" {
		return m.NameDE
	}
	return m.Name
}
