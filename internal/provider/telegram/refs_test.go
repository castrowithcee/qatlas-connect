package telegram

import (
	"encoding/base64"
	"encoding/binary"
	"os"
	"strings"
	"testing"
)

const refTestToken = "123456:legacy-fixture-token"

// A reference signed under the former key label is refused, and so is any other that the current key did
// not sign.
func TestOnlyTheCurrentKeySignsAReference(t *testing.T) {
	raw, err := os.ReadFile("testdata/legacy-ref.txt")
	if err != nil {
		t.Fatal(err)
	}
	data := func(ref string) parsedRef {
		t.Helper()
		p, ok := splitRefForTest(ref)
		if !ok {
			t.Fatalf("malformed reference %q", ref)
		}
		return p
	}
	c := &Client{token: refTestToken}
	fresh := signRef(refTestToken, refFile, "-1001", "canary-file-id")
	if id, err := c.checkRef(data(fresh)); err != nil || id != "canary-file-id" {
		t.Fatalf("checkRef(new) = %q, %v", id, err)
	}

	former := data(strings.TrimSpace(string(raw)))
	if string(former.signed) != string(data(fresh).signed) {
		t.Fatal("the stored reference names something else than the new one")
	}
	if _, err := c.checkRef(former); err == nil {
		t.Error("reference signed under the former label accepted")
	}
	if _, err := (&Client{token: "999:other"}).checkRef(data(fresh)); err == nil {
		t.Error("reference accepted for a foreign token")
	}
	forged := data(fresh)
	forged.signed = refSigned(refFile, "-1001", "other-id")
	if _, err := c.checkRef(forged); err == nil {
		t.Error("tampered reference accepted")
	}
}

// splitRefForTest decodes the signed part and tag of a reference without the target check of parseRef.
func splitRefForTest(ref string) (parsedRef, bool) {
	data, err := decodeRefBytes(ref)
	if err != nil || len(data) <= refTagBytes {
		return parsedRef{}, false
	}
	signed := data[:len(data)-refTagBytes]
	// kind, then the length-prefixed binding and id, as refSigned lays them out.
	n := int(binary.BigEndian.Uint16(signed[1:]))
	rest := signed[3+n:]
	m := int(binary.BigEndian.Uint16(rest))
	return parsedRef{signed: signed, tag: data[len(data)-refTagBytes:], id: string(rest[2 : 2+m])}, true
}

func decodeRefBytes(ref string) ([]byte, error) {
	return base64.RawURLEncoding.Strict().DecodeString(ref)
}
