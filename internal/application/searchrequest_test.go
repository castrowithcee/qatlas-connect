package application

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// A query over either bound is refused wherever the catalog is searched; one at the bound is answered.
func TestSearchRefusesAnOversizedQuery(t *testing.T) {
	core := New(capability.NewRegistry(), config.New(), nil, nil)
	for name, tt := range map[string]struct {
		query   string
		refused bool
	}{
		"terms at the bound":      {strings.Repeat("page ", maxQueryTerms), false},
		"too many terms":          {strings.Repeat("page ", maxQueryTerms+1), true},
		"characters at the bound": {strings.Repeat("ä", maxQueryRunes), false},
		"too many characters":     {strings.Repeat("ä", maxQueryRunes+1), true},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := core.Search(SearchRequest{Query: tt.query})
			var invalid *InvalidRequestError
			if errors.As(err, &invalid) != tt.refused {
				t.Fatalf("Search() = %v, want refused = %t", err, tt.refused)
			}
			if tt.refused && invalid.Message != "query is too long: at most 20 terms and 1000 characters" {
				t.Errorf("message = %q, want the bounds named", invalid.Message)
			}
		})
	}
}

func TestSuggestAnswersAnOverlongNameAtOnce(t *testing.T) {
	candidates := make([]string, 4000)
	for i := range candidates {
		candidates[i] = fmt.Sprintf("provider.things-%d.list", i)
	}
	start := time.Now()
	if got := Suggest(strings.Repeat("x", 100_000), candidates); got != "" {
		t.Errorf("Suggest() = %q, want no suggestion", got)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("Suggest() took %s, want less than a second", elapsed)
	}
}
