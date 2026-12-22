package googlemerchant

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// sourceAddress is a callback or fetch address, which may carry a credential. It is masked whole, before any
// cut, and never fetched.
type sourceAddress string

func (s *sourceAddress) UnmarshalJSON(b []byte) error {
	var text string
	if json.Unmarshal(b, &text) != nil || text == "" {
		*s = ""
		return nil
	}
	masked, _, _ := provider.MaskAddress(text)
	*s = sourceAddress(masked)
	return nil
}
