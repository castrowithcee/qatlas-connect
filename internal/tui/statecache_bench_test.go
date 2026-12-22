package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

const vaultScalePassphrase = "synthetic scale passphrase"

// countedVault counts how often the editor asks for the vault: nothing reads it without asking first.
type countedVault struct {
	Secrets
	asked int
}

func (c *countedVault) Vault() *vault.Vault {
	c.asked++
	return c.Secrets.Vault()
}

func vaultScaleYAML(credentials, connections int) []byte {
	var b strings.Builder
	b.WriteString("version: 1\nservices:\n  wiki:\n    provider: bookstack\n    base_url: https://wiki.example.invalid\n")
	b.WriteString("credentials:\n")
	for i := range credentials {
		fmt.Fprintf(&b, "  cred-%03d:\n    provider: bookstack\n    type: vault\n", i)
	}
	b.WriteString("connections:\n")
	for i := range connections {
		fmt.Fprintf(&b, "  conn-%03d:\n    service: wiki\n    credential: cred-%03d\n    description: synthetic\n    effects: [read]\n", i, i)
	}
	return []byte(b.String())
}

// vaultScaleModel is the editor over an unlocked, encrypted vault that holds one secret of each credential and
// agent tokens, and has approved every other connection.
func vaultScaleModel(tb testing.TB, credentials, connections, tokens int) (*Model, *countedVault) {
	tb.Helper()
	store := scaleStore(tb, 1)
	if err := os.WriteFile(store.Path(), vaultScaleYAML(credentials, connections), 0o600); err != nil {
		tb.Fatal(err)
	}
	cfg, err := store.Load()
	if err != nil {
		tb.Fatal(err)
	}
	v := vault.New(filepath.Dir(store.Path()))
	offer := func(string) (string, error) { return vaultScalePassphrase, nil }
	var approved []string
	for i := range credentials {
		if err := v.Set(fmt.Sprintf("cred-%03d", i), "token-id", "synthetic-value", offer); err != nil {
			tb.Fatal(err)
		}
	}
	for i := 0; i < connections; i += 2 {
		approved = append(approved, fmt.Sprintf("conn-%03d", i))
	}
	if _, _, err := approval.Approve(context.Background(), cfg, v, approved); err != nil {
		tb.Fatal(err)
	}
	for i := range tokens {
		if _, err := v.CreateToken(fmt.Sprintf("token-%02d", i), []string{"conn-000", "conn-001"}, nil); err != nil {
			tb.Fatal(err)
		}
	}
	resolver := secret.NewWith(func(string) string { return "" }, secret.NewMemoryStore(), nil, nil).WithVault(v, nil)
	counted := &countedVault{Secrets: resolver}
	model, err := buildModel(store, nil, counted, nil)
	if err != nil {
		tb.Fatalf("New() = %v", err)
	}
	model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return model, counted
}

// vaultScaleSections are the sections that show something of the vault, a rename found in it included.
var vaultScaleSections = map[string]section{"tokens": sectionTokens, "credentials": sectionCredentials,
	"connections": sectionConnections, "approvals": sectionApprovals, "overview": sectionOverview}

// BenchmarkVaultLists measures a key press with its draw, and the draw after the state was dropped, over
// 300 credentials in the vault, 51 connections and 20 tokens.
//
//	go test ./internal/tui -run '^$' -bench BenchmarkVaultLists -benchtime 3x
func BenchmarkVaultLists(b *testing.B) {
	model, _ := vaultScaleModel(b, 300, 51, 20)
	for name, s := range vaultScaleSections {
		b.Run(name+"/move-and-view", func(b *testing.B) {
			model.openSection(s)
			model.render()
			b.ResetTimer()
			for range b.N {
				model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
				model.render()
			}
		})
		b.Run(name+"/tick-and-view", func(b *testing.B) {
			model.openSection(s)
			model.render()
			b.ResetTimer()
			for range b.N {
				model.Update(vaultTickMsg{})
				model.render()
			}
		})
	}
}
