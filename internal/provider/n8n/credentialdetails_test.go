package n8n

import (
	"strings"
	"testing"
)

const detailsBase = `"name":"n","credential_type":"httpBasicAuth","data":{"user":"u"}`

func TestCredentialCreateSendsTheOptionalDetails(t *testing.T) {
	const plain = `{"data":{"user":"u"},"name":"n","type":"httpBasicAuth"`
	for arguments, want := range map[string]string{
		``:                               plain + `}`,
		`,"credential_id":"Own_id-1"`:    `{"data":{"user":"u"},"id":"Own_id-1","name":"n","type":"httpBasicAuth"}`,
		`,"description":"line one\ntwo"`: `{"data":{"user":"u"},"description":"line one\ntwo","name":"n","type":"httpBasicAuth"}`,
		`,"description":null`:            `{"data":{"user":"u"},"description":null,"name":"n","type":"httpBasicAuth"}`,
		`,"is_resolvable":false`:         `{"data":{"user":"u"},"isResolvable":false,"name":"n","type":"httpBasicAuth"}`,
	} {
		var calls []call
		env := newChangeEnvironment(t, &calls, changeServer(t, &calls, false))
		if _, err := env.confirmed(credentialsCreate.ID, "cmanage", `{`+detailsBase+arguments+`}`); err != nil ||
			len(calls) != 1 || calls[0].body != want {
			t.Errorf("%q: %v, %+v", arguments, err, calls)
		}
	}
}

func TestCredentialCreateRefusesInvalidDetailsBeforeAnySecretOrRequest(t *testing.T) {
	for _, arguments := range []string{
		`,"credential_id":""`, `,"credential_id":"a b"`, `,"credential_id":"` + strings.Repeat("a", 17) + `"`,
		`,"description":"` + strings.Repeat("d", 513) + `"`, `,"description":"a\u0000b"`, `,"description":1`,
		`,"is_resolvable":"true"`,
	} {
		var calls []call
		env := newChangeEnvironment(t, &calls, changeServer(t, &calls, false))
		_, err := env.confirmed(credentialsCreate.ID, "cmanage", `{`+detailsBase+arguments+`}`)
		if !isInvalidRequest(err) || len(calls) != 0 || *env.reads != 0 {
			t.Errorf("%q: %v, calls %d, reads %d", arguments, err, len(calls), *env.reads)
		}
	}
}
