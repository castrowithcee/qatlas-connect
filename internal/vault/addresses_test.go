package vault

import "testing"

func mailScope(addresses ...ServiceAddress) Scope {
	return Scope{Connection: "mail", Credential: "wiki-reader", Provider: "testmail", Effects: []string{"read"},
		Addresses: addresses}
}

// Scopes without further addresses keep the fingerprints they had before addresses existed; the values were
// computed by the code of that time.
func TestFingerprintWithoutAddressesIsUnchanged(t *testing.T) {
	small := Scope{Connection: "work", Credential: "wiki-reader", Provider: "bookstack",
		Origin: "https://wiki.example.test", Effects: []string{"read"}}
	full := Scope{Connection: "work", Credential: "wiki-reader", Provider: "bookstack", Origin: "https://wiki.example.test",
		Effects: []string{"read", "create"}, Targets: []string{"shelf/1"}, Tools: []string{"bookstack.pages.list"},
		Exclude: []string{"shelf/2"}, Paths: []string{"/srv/a"}, FilesRead: []string{"/srv/in"}, FilesWrite: []string{"/srv/out"},
		Forward: []ForwardSecret{{Name: "shared", Fields: []string{"user"}}}, Disabled: true,
		ActiveUntil: "2030-01-01T00:00:00Z", ServiceAccount: "robot", CACertificates: []string{"aa01"}}
	empty := full
	empty.Addresses = []ServiceAddress{}
	for _, tt := range []struct {
		scope       Scope
		label, want string
	}{
		{small, fingerprintLabel, "b2971c72d6a7b99b95ad714a878a3c46bc34e31261f3abd26cca54f60db44825"},
		{full, fingerprintLabel, "835b8f4251767f2c812cb30bd488f29535e894da3353c0c54fcf6f1c5c88bb7c"},
		{empty, fingerprintLabel, "835b8f4251767f2c812cb30bd488f29535e894da3353c0c54fcf6f1c5c88bb7c"},
		{full, legacyFingerprintLabel, "b4b8cfee6c26a8b68c6ef67bca738313e4320cf783f36ccb3f3df96a1f0075d6"},
	} {
		if got := fingerprintWith(tt.label, tt.scope, "id-1"); got != tt.want {
			t.Errorf("fingerprint = %s, want %s", got, tt.want)
		}
	}
}

// Every address, its purpose and its encryption is told apart, whatever text one of them holds; the order in
// which they are given means nothing.
func TestFingerprintTellsAddressesApart(t *testing.T) {
	receive := ServiceAddress{"receive", "imaps://a.example.test:993"}
	send := ServiceAddress{"send", "smtps://b.example.test:465"}
	scopes := map[string]Scope{
		"both":            mailScope(receive, send),
		"none":            mailScope(),
		"only receive":    mailScope(receive),
		"only send":       mailScope(send),
		"swapped":         mailScope(ServiceAddress{"receive", send.Address}, ServiceAddress{"send", receive.Address}),
		"moved":           mailScope(receive, ServiceAddress{"send", "smtps://c.example.test:465"}),
		"another port":    mailScope(receive, ServiceAddress{"send", "smtps://b.example.test:466"}),
		"other TLS":       mailScope(receive, ServiceAddress{"send", "smtp+starttls://b.example.test:465"}),
		"joined purposes": mailScope(ServiceAddress{"receivesend", receive.Address + send.Address}),
		"quoted in one":   mailScope(ServiceAddress{"receive", receive.Address + `"},{"purpose":"send","address":"` + send.Address}),
	}
	origin := mailScope()
	origin.Origin = receive.Address
	scopes["as endpoint"] = origin
	seen, keys := map[string]string{}, map[string]string{}
	for name, scope := range scopes {
		fingerprint := Fingerprint(scope, "id-1")
		if other, taken := seen[fingerprint]; taken {
			t.Errorf("%q and %q have one fingerprint", name, other)
		}
		if other, taken := keys[scope.AddressKey()]; taken {
			t.Errorf("%q and %q have one address key", name, other)
		}
		seen[fingerprint], keys[scope.AddressKey()] = name, name
	}
	if reordered := mailScope(send, receive); Fingerprint(reordered, "id-1") != Fingerprint(scopes["both"], "id-1") ||
		!reordered.SameAddresses(scopes["both"]) {
		t.Error("the order of the addresses changes the approval")
	}
}

// The addresses an approval was given for are kept, so a change can be shown.
func TestApprovalKeepsTheAddresses(t *testing.T) {
	lowWorkFactor(t)
	v := New(t.TempDir())
	if err := v.Set("wiki-reader", "token", "synthetic-token", offering("s3cret-phrase")); err != nil {
		t.Fatal(err)
	}
	scope := mailScope(ServiceAddress{"send", "smtps://b.example.test:465"}, ServiceAddress{"receive", "imaps://a.example.test:993"})
	if err := v.Approve([]Scope{scope}); err != nil {
		t.Fatal(err)
	}
	approvals, err := v.Approvals()
	if err != nil || !approvals["mail"].Scope.SameAddresses(scope) || v.CheckApproval(scope) != nil {
		t.Errorf("stored approval = %+v, %v", approvals["mail"], err)
	}
}
