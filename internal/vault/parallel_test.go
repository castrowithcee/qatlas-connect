package vault

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// unlockedVaults returns n vaults on one directory, each unlocked on its own as a process of its own would.
func unlockedVaults(t *testing.T, n int) []*Vault {
	t.Helper()
	lowWorkFactor(t)
	dir := t.TempDir()
	if err := New(dir).Set("wiki-reader", "token", "synthetic-token", offering("s3cret-phrase")); err != nil {
		t.Fatal(err)
	}
	out := make([]*Vault, n)
	for i := range out {
		out[i] = New(dir)
		if _, err := out[i].Unlock("s3cret-phrase"); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// together runs every change at the same moment and fails the test with their errors.
func together(t *testing.T, changes ...func() error) {
	t.Helper()
	start, errs := make(chan struct{}), make([]error, len(changes))
	var wg sync.WaitGroup
	for i, change := range changes {
		wg.Go(func() {
			<-start
			errs[i] = change()
		})
	}
	close(start)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func tokenNames(t *testing.T, v *Vault) map[string]bool {
	t.Helper()
	tokens, err := v.Tokens()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, token := range tokens {
		names[token.Name] = true
	}
	return names
}

func TestParallelTokensAreAllStored(t *testing.T) {
	vaults := unlockedVaults(t, 8)
	var changes []func() error
	for i, v := range vaults {
		changes = append(changes, func() error {
			_, err := v.CreateToken(fmt.Sprintf("agent-%d", i), []string{"wiki"}, nil)
			return err
		})
	}
	together(t, changes...)
	if names := tokenNames(t, vaults[0]); len(names) != len(vaults) {
		t.Errorf("tokens = %v, want all %d", names, len(vaults))
	}
}

func TestRevokedTokenStaysRevoked(t *testing.T) {
	vaults := unlockedVaults(t, 4)
	for round := range 10 {
		revoked := fmt.Sprintf("revoked-%d", round)
		if _, err := vaults[0].CreateToken(revoked, []string{"wiki"}, nil); err != nil {
			t.Fatal(err)
		}
		changes := []func() error{func() error { return vaults[0].RevokeToken(revoked) }}
		for i, v := range vaults[1:] {
			changes = append(changes, func() error {
				_, err := v.CreateToken(fmt.Sprintf("other-%d-%d", round, i), []string{"wiki"}, nil)
				return err
			})
		}
		together(t, changes...)
		if tokenNames(t, vaults[0])[revoked] {
			t.Fatalf("round %d: the revoked token is back", round)
		}
	}
	if names := tokenNames(t, vaults[0]); len(names) != 30 {
		t.Errorf("%d tokens, want the 30 created meanwhile", len(names))
	}
}

// Changes of different settings, each from the settings its window showed before the other wrote, all hold.
func TestParallelSettingsAllHold(t *testing.T) {
	vaults := unlockedVaults(t, 4)
	for round := 1; round <= 10; round++ {
		shown, err := vaults[0].Settings()
		if err != nil {
			t.Fatal(err)
		}
		want := shown
		want.IdleTimeout, want.AdminTimeout = time.Duration(round)*time.Hour, time.Duration(round)*time.Minute
		want.RetentionDays, want.Update = round, []UpdateBehaviour{UpdateHandover, UpdateLock}[round%2]
		idle, admin, days := shown, shown, shown
		idle.IdleTimeout, admin.AdminTimeout, days.RetentionDays = want.IdleTimeout, want.AdminTimeout, want.RetentionDays
		together(t,
			func() error { return vaults[0].ChangeSettings(shown, idle) },
			func() error { return vaults[1].ChangeSettings(shown, admin) },
			func() error { return vaults[2].ChangeSettings(shown, days) },
			func() error { return vaults[3].SetUpdateBehaviour(want.Update) })
		if got, err := vaults[0].Settings(); err != nil || got != want {
			t.Fatalf("round %d: Settings() = %+v, %v, want %+v", round, got, err, want)
		}
	}
}

// A settings.age that is not trusted is replaced whole.
func TestChangeSettingsReplacesUntrustedSettings(t *testing.T) {
	v := unlockedVaults(t, 1)[0]
	writeSealed(t, v, settingsFile, []byte("{}"))
	next := DefaultSettings()
	next.RetentionDays = 7
	if err := v.ChangeSettings(SafeSettings(), next); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Settings(); err != nil || got != next {
		t.Errorf("Settings() = %+v, %v, want %+v", got, err, next)
	}
}
