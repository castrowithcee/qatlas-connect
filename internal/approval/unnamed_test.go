package approval

import "testing"

// A save approves a connection open without a named change only when it was never approved before.
func TestDirectApprovableRefusesAnUnnamedChange(t *testing.T) {
	if DirectApprovable(Change{}) {
		t.Error("DirectApprovable() = true for a change no field names")
	}
	if !DirectApprovable(Change{New: true}) {
		t.Error("DirectApprovable() = false for a new connection")
	}
}
