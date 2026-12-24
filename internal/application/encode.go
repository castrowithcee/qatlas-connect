package application

import "github.com/castrowithcee/qatlas-connect/internal/provider"

// EncodeJSON is json.Marshal without the HTML escaping of <, > and &. An outer json.Marshal escapes what a
// MarshalJSON or a RawMessage holds again, so every stage of an output has to use it.
func EncodeJSON(value any) ([]byte, error) { return provider.EncodeJSON(value) }
