package vault

import "testing"

// wantEntry checks the token and the entry id v reads for name; an empty id is not checked.
func wantEntry(t *testing.T, v *Vault, name, value, id string) {
	t.Helper()
	got, _, _, err := v.Get(name, "token", nil)
	if err != nil || got != value {
		t.Errorf("Get(%s) = %q, %v, want %q", name, got, err, value)
	}
	if gotID, _, err := v.CredentialID(name); err != nil || id != "" && gotID != id {
		t.Errorf("CredentialID(%s) = %q, %v, want %q", name, gotID, err, id)
	}
}

// Two windows that each unlocked the same vault: what one stores, the other reads, entry id included, and a
// later write of the other keeps it.
func TestUnlockedVaultReadsWhatAnotherProcessStored(t *testing.T) {
	lowWorkFactor(t)
	dir := t.TempDir()
	first, second := New(dir), New(dir)
	if err := first.Set("wiki-reader", "token", "old", offering("s3cret-phrase")); err != nil {
		t.Fatal(err)
	}
	wantEntry(t, first, "wiki-reader", "old", "")

	if _, err := second.Delete("wiki-reader", "token", offering("s3cret-phrase")); err != nil {
		t.Fatal(err)
	}
	if err := second.Set("wiki-reader", "token", "new", nil); err != nil {
		t.Fatal(err)
	}
	id, held, err := second.CredentialID("wiki-reader")
	if err != nil || !held {
		t.Fatalf("CredentialID() = %v, %v", held, err)
	}
	wantEntry(t, first, "wiki-reader", "new", id)
	if snap, err := first.Snapshot(); err != nil || snap.Secrets["wiki-reader"]["token"] != "new" {
		t.Errorf("Snapshot() in the first window = %v, want the value the second stored", err)
	}

	if err := first.Set("other", "token", "x", nil); err != nil {
		t.Fatal(err)
	}
	for _, v := range []*Vault{first, second} {
		wantEntry(t, v, "wiki-reader", "new", id)
		wantEntry(t, v, "other", "x", "")
	}
}
