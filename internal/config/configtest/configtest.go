// Package configtest helps the tests of other packages check configurations.
package configtest

import (
	"io"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// Decode is config.Decode for a file that must be sound: it also returns the faults of single entries, which
// config.Decode admits because they only lock the connections they concern.
func Decode(r io.Reader, providers ...config.ProviderCatalog) (*config.Config, error) {
	cfg, err := config.Decode(r, providers...)
	if err == nil {
		err = cfg.Validate()
	}
	return cfg, err
}
