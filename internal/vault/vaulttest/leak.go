package vaulttest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
)

// Leaked returns the first of values that data holds as it is, encoded as JSON or anywhere within base64, or "".
func Leaked(data []byte, values ...string) string {
	for _, value := range values {
		for _, form := range formsOf(value) {
			if bytes.Contains(data, form) {
				return value
			}
		}
	}
	return ""
}

func formsOf(value string) [][]byte {
	escaped, _ := json.Marshal(value)
	var plain bytes.Buffer
	encoder := json.NewEncoder(&plain)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	forms := [][]byte{[]byte(value), bytes.Trim(escaped, `"`), bytes.Trim(plain.Bytes(), "\"\n")}
	for _, encoding := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		for before := range 3 {
			// Characters that also hold bits of the bytes beside the value are left out.
			text := encoding.EncodeToString(append(make([]byte, before), value...))
			forms = append(forms, []byte(text[(before*8+5)/6:(before+len(value))*8/6]))
		}
	}
	return forms
}
