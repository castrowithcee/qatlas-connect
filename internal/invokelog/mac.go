package invokelog

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-kit/auditlog"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// keyLabel is the HKDF context the log key is derived with, so the log key is never the vault's key
// itself, nor any key the vault derives for another purpose. Every entry is signed under it.
const keyLabel = "qatlas-connect invocation log v1"

// currentMACKey is the key ID that names keyLabel as mac_key in a signed line. A signed line without mac_key
// is under the former label, whose key is not derived; see currentLabelChecker.
const currentMACKey = 2

// Key is the log key, derived from the vault's own key; see DeriveKey. It signs entries and checks the
// check values of stored lines, and it never hands out its bytes. A nil Key signs nothing.
type Key = auditlog.Key

// Checker checks the check values of stored lines. A *Key is one; the vault process offers another that
// answers without ever handing out the key.
type Checker = auditlog.Checker

// DeriveKey returns the log key of the vault whose private key is key, signing and checking under keyLabel.
// The secret is the age text of the key's previous key when it has one, else of the key itself, so a vault
// that moves to a hybrid key keeps its log key and every line signed before the move stays checkable. The
// same vault key always yields the same log key, in the vault process and in a process that unlocked the
// vault itself alike; another vault key, a new one after 'vault encrypt' included, yields another.
func DeriveKey(key *kitvault.Key) (*Key, error) {
	if key == nil {
		return nil, errors.New("no vault key to derive the log key from")
	}
	if previous := key.Previous(); previous != nil {
		key = previous
	}
	// key has no previous key here, so Text holds the one key alone.
	secret := []byte(key.Text())
	defer clear(secret)
	return auditlog.DeriveKeys(secret, auditlog.KeyLabel{Label: keyLabel, ID: currentMACKey})
}

// currentLabelChecker asks Checker only about lines that name a key. A signed line that names none is under
// the former label and cannot be checked, which is no sign of a change: it passes here, former holds its
// sequence number, and the reports show it as unchecked. The hash chain covers it all the same.
type currentLabelChecker struct {
	Checker
	former map[uint64]bool
}

func (c currentLabelChecker) Check(lines [][]byte) ([]bool, error) {
	valid := make([]bool, len(lines))
	var asked [][]byte
	var at []int
	for i, line := range lines {
		var named struct {
			Seq    uint64          `json:"seq"`
			MACKey json.RawMessage `json:"mac_key"`
		}
		if json.Unmarshal(line, &named) == nil && named.MACKey == nil {
			valid[i], c.former[named.Seq] = true, true
			continue
		}
		asked, at = append(asked, line), append(at, i)
	}
	if len(asked) == 0 {
		return valid, nil
	}
	results, err := c.Checker.Check(asked)
	if err != nil {
		return nil, err
	}
	if len(results) != len(asked) {
		return nil, errors.New("the checker answered for the wrong number of lines")
	}
	for i, ok := range results {
		valid[at[i]] = ok
	}
	return valid, nil
}

// currentLabelOnly wraps checker in a currentLabelChecker and returns its former; a nil checker stays nil.
func currentLabelOnly(checker Checker) (Checker, map[uint64]bool) {
	if checker == nil {
		return nil, nil
	}
	former := map[uint64]bool{}
	return currentLabelChecker{checker, former}, former
}
