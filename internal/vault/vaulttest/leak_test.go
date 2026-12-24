package vaulttest

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestLeakedFindsEveryForm(t *testing.T) {
	const value = "synthetic-<value>\n\"a\"\xc3\xbc/+"
	quoted, _ := json.Marshal(map[string]string{"v": value})
	raw := []byte("{\"v\":\"synthetic-<value>\\n\\\"a\\\"\xc3\xbc/+\"}")
	found := map[string][]byte{"plain": []byte("x" + value + "y"), "JSON": quoted, "JSON without HTML escapes": raw}
	for _, before := range []string{"", "a", "ab", "abc"} {
		text := []byte(before + value + "after")
		found["base64 after "+before] = []byte(base64.StdEncoding.EncodeToString(text))
		found["base64 for URLs after "+before] = []byte(base64.URLEncoding.EncodeToString(text))
	}
	for name, data := range found {
		if got := Leaked(data, "synthetic-other", value); got != value {
			t.Errorf("%s: Leaked() = %q, want the value", name, got)
		}
	}
	if got := Leaked([]byte("nothing of synthetic-<value> alone"), value); got != "" {
		t.Errorf("Leaked() = %q, want nothing", got)
	}
}
