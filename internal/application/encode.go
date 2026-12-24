package application

import (
	"bytes"
	"encoding/json"
)

// EncodeJSON is json.Marshal without the HTML escaping of <, > and &. An outer json.Marshal escapes what a
// MarshalJSON or a RawMessage holds again, so every stage of an output has to use it.
func EncodeJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte{'\n'}), nil
}
