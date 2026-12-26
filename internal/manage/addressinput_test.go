package manage

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

func TestComposeAddress(t *testing.T) {
	for _, c := range []struct {
		form             config.AddressForm
		host, port, want string
		err              error
	}{
		{config.AddressIMAPS, " a.example.test ", "993", "imaps://a.example.test:993", nil},
		{config.AddressIMAPS, "a.example.test", "", "imaps://a.example.test", nil},
		{config.AddressIMAPS, "", "993", "", nil},
		{config.AddressSMTPS, "::1", "465", "smtps://[::1]:465", nil},
		{config.AddressSMTPS, "[::1]", "465", "smtps://[::1]:465", nil},
		{config.AddressHTTPS, "a.example.test/api", "443", "https://a.example.test:443/api", nil},
		{config.AddressIMAPS, "imaps://a.example.test", "993", "", ErrAddressHostIsURL},
		{config.AddressIMAPS, "a.example.test:993", "993", "", ErrAddressHostHasPort},
		{config.AddressIMAPS, "a.example.test/x", "993", "", ErrAddressHostHasPath},
		{config.AddressIMAPS, "a.example.test", "70000", "", ErrAddressPort},
		{"https://b.example.test/x", "a.example.test", "443", "", ErrAddressForm},
	} {
		got, err := ComposeAddress(AddressInput{Form: c.form, Host: c.host, Port: c.port})
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("ComposeAddress(%s %q %q) = %q, %v; want %q, %v", c.form, c.host, c.port, got, err, c.want, c.err)
		}
	}
}

func TestSplitAddress(t *testing.T) {
	declared := config.AddressMetadata{Forms: []config.AddressFormMetadata{{Form: config.AddressHTTPS}}}
	got, ok := SplitAddress("https://A.example.test/api", declared)
	if want := (AddressInput{Form: config.AddressHTTPS, Host: "a.example.test/api", Port: "443"}); !ok || got != want {
		t.Errorf("SplitAddress = %+v, %v; want %+v", got, ok, want)
	}
	if _, ok := SplitAddress("imaps://a.example.test", declared); ok {
		t.Error("a form the address does not have was accepted")
	}
}
