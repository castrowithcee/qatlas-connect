package provider

import (
	"strings"
	"testing"
)

func TestMaskAddress(t *testing.T) {
	for _, tt := range []struct {
		raw    string
		want   string
		masked bool
	}{
		{"https://hooks.example.com/github-webhook", "https://hooks.example.com/github-webhook", false},
		{"https://hooks.slack.com/services/T000/B000/abcdefghij", "https://hooks.slack.com/services/***/***/***", true},
		{"https://discord.com/api/webhooks/123456/TokenValue_x", "https://discord.com/api/webhooks/***/***", true},
		{"https://example.com/hook?token=abc&x", "https://example.com/hook?token=***&x", true},
		{"https://user:pass@example.com:8443/hook#frag", "https://***@example.com:8443/hook", true},
		{"https://example.com/Hook", "https://example.com/***", true},
		{"ftp://example.com/hook", "[unreadable address]", true},
		{"not a url", "[unreadable address]", true},
		{"https://example.com/hook\x00x", "[unreadable address]", true},
		{"https://hooks.slack.com/services/T1/B2/TOKEN", "https://hooks.slack.com/services/***/***/***", true},
		{"https://h.example/p/TOKEN?k=V#f", "https://h.example/***/***?k=***", true},
	} {
		got, masked, _ := MaskAddressKeepingBareKeys(tt.raw)
		if got != tt.want || masked != tt.masked {
			t.Errorf("MaskAddressKeepingBareKeys(%q) = %q, %t, want %q, %t", tt.raw, got, masked, tt.want, tt.masked)
		}
	}
	long := "https://example.com/" + strings.Repeat("a", 300)
	if got, _, cut := MaskAddress("https://example.com/hook?" + strings.Repeat("k", 5) + "=" + long); len(got) > addressLimit || cut {
		t.Errorf("a long address = %d bytes, cut %t", len(got), cut)
	}
	if got, _, cut := MaskAddress("https://example.com/hook?" + strings.Repeat("k=1&", 100)); !cut || len(got) != addressLimit {
		t.Errorf("a long query = %d bytes, cut %t, want a cut at the bound", len(got), cut)
	}
}

func TestMaskAddressHidesAQueryKeyWithoutAValue(t *testing.T) {
	for _, tt := range []struct{ raw, want string }{
		{"https://h.example/hook?TOKEN", "https://h.example/hook?***"},
		{"https://h.example/hook?token=abc&x", "https://h.example/hook?token=***&***"},
		{"https://h.example/hook?TOKEN==", "https://h.example/hook?***=***"},
		{"https://h.example/hook?TOKEN;a=1", "https://h.example/hook?***=***"},
	} {
		if got, masked, _ := MaskAddress(tt.raw); got != tt.want || !masked {
			t.Errorf("MaskAddress(%q) = %q, %t, want %q", tt.raw, got, masked, tt.want)
		}
	}
}
