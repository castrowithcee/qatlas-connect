package config

import "testing"

func TestNameInFallsBackToTheName(t *testing.T) {
	m := ProviderMetadata{Name: "Example", NameDE: "Beispiel"}
	if m.NameIn(false) != "Example" || m.NameIn(true) != "Beispiel" {
		t.Errorf("names = %q, %q", m.NameIn(false), m.NameIn(true))
	}
	if (ProviderMetadata{Name: "Example"}).NameIn(true) != "Example" {
		t.Error("a provider without a German name must keep its name")
	}
}
