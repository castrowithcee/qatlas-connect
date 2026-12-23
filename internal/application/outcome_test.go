package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// outcomeCanary is a registered value with characters that JSON and %q escape.
const outcomeCanary = `canary"<9f3a>\value`

func canaryRedactor() *redact.Redactor {
	redactor := &redact.Redactor{}
	redactor.Add(outcomeCanary)
	return redactor
}

func carried(err error, redactor *redact.Redactor) error {
	return DecodeOutcome(Outcome{Err: err}.Encode(redactor)).Err
}

// constantTypes are the named string types an error may hold. They are carried without redaction, so a type
// belongs here only where it never holds text from outside the program.
var constantTypes = map[reflect.Type]bool{
	reflect.TypeFor[provider.Class]():    true,
	reflect.TypeFor[provider.Cause]():    true,
	reflect.TypeFor[config.Refusal]():    true,
	reflect.TypeFor[config.LocalFiles](): true,
	reflect.TypeFor[output.Format]():     true,
}

// fill sets every field below value, strings to text, booleans to flag, and an error to cause. It fails for
// a kind that mapText does not handle.
func fill(t *testing.T, value reflect.Value, text string, flag bool, cause error) {
	t.Helper()
	switch kind := value.Kind(); {
	case !value.CanSet():
		t.Fatalf("a field of type %s is not exported, so it would be lost", value.Type())
	case value.Type() == reflect.TypeFor[error]():
		value.Set(reflect.ValueOf(cause))
	case value.Type() == reflect.TypeFor[string]():
		value.SetString(text)
	case constantTypes[value.Type()]:
		value.SetString("constant")
	case kind == reflect.Bool:
		value.SetBool(flag)
	case value.CanInt():
		value.SetInt(7)
	case value.CanUint():
		value.SetUint(7)
	case kind == reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		fill(t, value.Elem(), text, flag, cause)
	case kind == reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 2, 2))
		fill(t, value.Index(0), text, flag, cause)
		fill(t, value.Index(1), text+" 2", flag, cause)
	case kind == reflect.Struct:
		for i := range value.NumField() {
			fill(t, value.Field(i), text, flag, cause)
		}
	default:
		t.Fatalf("an error holds a %s, which mapText does not carry", value.Type())
	}
}

// tree lists err and everything it wraps in order: the text of each error and its type where that is carried.
func tree(err error, depth int) []string {
	if err == nil {
		return nil
	}
	kind := "other"
	if typ := reflect.TypeOf(err); typ.Kind() == reflect.Pointer && errorTypes[typ.Elem().String()] == typ.Elem() {
		kind = typ.Elem().String()
	}
	lines := []string{fmt.Sprintf("%d %s %s", depth, kind, err)}
	switch wrapper := err.(type) {
	case interface{ Unwrap() []error }:
		for _, cause := range wrapper.Unwrap() {
			lines = append(lines, tree(cause, depth+1)...)
		}
	case interface{ Unwrap() error }:
		lines = append(lines, tree(wrapper.Unwrap(), depth+1)...)
	}
	return lines
}

func checkCarried(t *testing.T, before error) {
	t.Helper()
	after := carried(before, nil)
	if got, want := tree(after, 0), tree(before, 0); !reflect.DeepEqual(got, want) {
		t.Errorf("carried\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got, want := ErrorCode(after), ErrorCode(before); got != want {
		t.Errorf("code = %q, want %q", got, want)
	}
	for _, s := range sentinels {
		if errors.Is(after, s.err) != errors.Is(before, s.err) {
			t.Errorf("errors.Is with %s = %t, want %t", s.name, errors.Is(after, s.err), errors.Is(before, s.err))
		}
	}
}

func withoutCause(err error) any {
	value := reflect.New(reflect.TypeOf(err).Elem())
	value.Elem().Set(reflect.ValueOf(err).Elem())
	if i := causeField(value.Elem().Type()); i >= 0 {
		value.Elem().Field(i).SetZero()
	}
	return value.Interface()
}

func TestOutcomeKeepsEveryFieldOfEveryErrorType(t *testing.T) {
	cause := fmt.Errorf("deep: %w", vaultproc.ErrReplaced)
	for kind, typ := range errorTypes {
		for _, text := range []string{"plain <text>", "bytes \xff\xfe\"", bytesMark + "x", ""} {
			for _, flag := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%q/%t", kind, text, flag), func(t *testing.T) {
					value := reflect.New(typ)
					fill(t, value.Elem(), text, flag, cause)
					before := value.Interface().(error)
					checkCarried(t, before)
					checkCarried(t, fmt.Errorf("outer: %w", before))
					if got, want := withoutCause(carried(before, nil)), withoutCause(before); !reflect.DeepEqual(got, want) {
						t.Errorf("carried %#v, want %#v", got, want)
					}
				})
			}
		}
	}
}

func TestOutcomeHoldsNoSecretInAnyField(t *testing.T) {
	redactor := canaryRedactor()
	cause := errors.New("cause " + outcomeCanary)
	for kind, typ := range errorTypes {
		t.Run(kind, func(t *testing.T) {
			value := reflect.New(typ)
			fill(t, value.Elem(), "a "+outcomeCanary+" b", true, cause)
			before := value.Interface().(error)
			form := Outcome{Err: before}.Encode(redactor)
			if bytes.Contains(form, []byte("9f3a")) || bytes.Contains(form, []byte(bytesMark[1:])) {
				t.Errorf("the form holds the secret: %s", form)
			}
			after := DecodeOutcome(form).Err
			if after.Error() != redactor.Error(before) || ErrorCode(after) != ErrorCode(before) {
				t.Errorf("carried %q (%s), want %q (%s)", after, ErrorCode(after), redactor.Error(before), ErrorCode(before))
			}
		})
	}
}

// quietError wraps an error that its own message does not show.
type quietError struct{ cause error }

func (e *quietError) Error() string { return "quiet" }
func (e *quietError) Unwrap() error { return e.cause }

func TestOutcomeKeepsTheOrderOfWrappedErrors(t *testing.T) {
	missing := &secret.MissingSecretError{Credential: "wiki", Role: "token", Type: config.CredentialTypeKeyring,
		Checked: []string{"the keyring (locked)"}, Err: fmt.Errorf("%w: %w", secret.ErrUnavailable, secret.ErrLocked)}
	failure := &provider.Error{Class: provider.ClassTimeout, Op: "list", Message: "too late"}
	for name, err := range map[string]error{
		"plain":            errors.New("encode the answer"),
		"empty":            errors.New(""),
		"canceled":         context.Canceled,
		"deadline":         fmt.Errorf("wait: %w", context.DeadlineExceeded),
		"no such file":     &fs.PathError{Op: "open", Path: "/x", Err: fs.ErrNotExist},
		"no passphrase":    vault.ErrNoPassphrase,
		"nested types":     fmt.Errorf("a: %w", fmt.Errorf("b: %w", missing)),
		"provider first":   errors.Join(failure, missing, context.Canceled),
		"secret first":     errors.Join(missing, failure),
		"two causes":       fmt.Errorf("%w; %w", &InvalidRequestError{Message: "x"}, failure),
		"join in a type":   &config.InvalidError{Path: "c.yaml", Err: errors.Join(errors.New("one"), errors.New("two"))},
		"join of joins":    errors.Join(errors.Join(failure), fmt.Errorf("c: %w", errors.Join(missing))),
		"vault process":    &secret.VaultProcessError{Credential: "wiki", Role: "token", Err: &vaultproc.PeerError{PID: 7, Err: vaultproc.ErrVersion}},
		"type of its own":  &quietError{cause: &quietError{cause: failure}},
		"config conflict":  &config.ConflictError{Path: "c.yaml"},
		"faulty connector": &config.FaultyConnectionError{Name: "wiki"},
	} {
		t.Run(name, func(t *testing.T) { checkCarried(t, err) })
	}
}

func TestOutcomeWithholdsTextTheMessageDoesNotShow(t *testing.T) {
	form := Outcome{Err: &quietError{cause: errors.New("internal detail")}}.Encode(nil)
	if bytes.Contains(form, []byte("internal detail")) {
		t.Errorf("the form holds a text no surface prints: %s", form)
	}
	if after := DecodeOutcome(form).Err; after.Error() != "quiet" || errors.Unwrap(after).Error() != withheldText {
		t.Errorf("carried %q wrapping %q", after, errors.Unwrap(after))
	}
}

// The message of an error may depend on the program that prints it; the one of the first process counts.
func TestOutcomeKeepsTheTextOfTheFirstProcess(t *testing.T) {
	form := Outcome{Err: &PolicyDeniedError{Operation: "x"}}.Encode(nil)
	form = bytes.Replace(form, []byte("policy denied tool"), []byte("the policy denied"), 1)
	after := DecodeOutcome(form).Err
	var denied *PolicyDeniedError
	if after.Error() != `the policy denied "x"` || !errors.As(after, &denied) || denied.Operation != "x" {
		t.Errorf("carried %q", after)
	}
}

func TestOutcomeKeepsResponseAndAudit(t *testing.T) {
	want := Outcome{
		Response: InvokeResponse{Operation: "wiki.pages.get", Version: 2, Connection: "wiki",
			Result: json.RawMessage(`{"html":"\u003cb\u003e & <i>","n":12345678901234567890,"z":1.0,"a":null}`)},
		Audit: []byte("qconnect: warning: late \xff " + outcomeCanary + "\n" + `{"request_id":"1","operation":"x"}` + "\n"),
	}
	got := DecodeOutcome(want.Encode(canaryRedactor()))
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if !reflect.DeepEqual(got.Response, want.Response) {
		t.Errorf("response = %+v, want %+v", got.Response, want.Response)
	}
	if audit := canaryRedactor().Apply(string(want.Audit)); string(got.Audit) != audit {
		t.Errorf("audit = %q, want %q", got.Audit, audit)
	}

	failed := Outcome{Err: context.Canceled, Audit: want.Audit}
	if got := DecodeOutcome(failed.Encode(nil)); got.Err != context.Canceled || !bytes.Equal(got.Audit, want.Audit) {
		t.Errorf("failed outcome = %+v", got)
	}
	broken := Outcome{Response: InvokeResponse{Result: json.RawMessage(`{`)}}
	if err := DecodeOutcome(broken.Encode(nil)).Err; err == nil || err.Error() != errUnreadableOutcome.Error() {
		t.Errorf("a result that is no JSON = %v", err)
	}
}

func TestDecodeOutcomeRefusesBrokenInput(t *testing.T) {
	const denied = `{"error":{"kind":"application.PolicyDeniedError","text":"t","fields":{"Operation":"x"}}}`
	if err := DecodeOutcome([]byte(denied)).Err; ErrorCode(err) != CodePolicyDenied {
		t.Fatalf("the intact form = %v", err)
	}
	for name, form := range map[string]string{
		"empty":                "",
		"null":                 "null",
		"no outcome":           `{}`,
		"other member":         `{"error":{"kind":"wrap","text":"t"},"more":1}`,
		"second value":         denied + `{}`,
		"trailing text":        denied + `x`,
		"response and error":   `{"response":{"operation":"x","version":1,"connection":"c","result":1},"error":{"kind":"wrap","text":"t"}}`,
		"null response":        `{"response":null}`,
		"incomplete response":  `{"response":{"operation":"x","version":1,"connection":"c"}}`,
		"unknown kind":         `{"error":{"kind":"application.NewError","text":"t","fields":{}}}`,
		"unknown nested kind":  `{"error":{"kind":"wrap","text":"t","causes":[{"kind":"new","text":"u"}]}}`,
		"no kind":              `{"error":{"text":"t"}}`,
		"unknown sentinel":     `{"error":{"kind":"sentinel","text":"io.Unknown"}}`,
		"sentinel with cause":  `{"error":{"kind":"sentinel","text":"io.EOF","causes":[{"kind":"wrap","text":"u"}]}}`,
		"unknown match":        `{"error":{"kind":"wrap","text":"t","is":["io.Unknown"]}}`,
		"wrap with two causes": `{"error":{"kind":"wrap","text":"t","causes":[{"kind":"wrap","text":"u"},{"kind":"wrap","text":"v"}]}}`,
		"wrap with fields":     `{"error":{"kind":"wrap","text":"t","fields":{}}}`,
		"type without fields":  strings.Replace(denied, `,"fields":{"Operation":"x"}`, "", 1),
		"missing field":        strings.Replace(denied, `"Operation":"x"`, "", 1),
		"other field":          strings.Replace(denied, `"Operation"`, `"operation2"`, 1),
		"field of other type":  strings.Replace(denied, `"x"`, `1`, 1),
		"cause without a field": strings.Replace(denied, `"text":"t"`,
			`"text":"t","causes":[{"kind":"wrap","text":"u"}]`, 1),
		"type without its cause": `{"error":{"kind":"localipc.PeerError","text":"t","fields":{"PID":0,"Err":null}}}`,
		"bad bytes":              `{"error":{"kind":"wrap","text":"\u0000base64:?"}}`,
		"bad bytes in a field":   strings.Replace(denied, `"x"`, `"\u0000base64:?"`, 1),
		"bad bytes in audit":     `{"audit":"\u0000base64:?","error":{"kind":"wrap","text":"t"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			got := DecodeOutcome([]byte(form))
			if got.Err != errUnreadableOutcome || !reflect.DeepEqual(got.Response, InvokeResponse{}) {
				t.Errorf("DecodeOutcome(%s) = %+v", form, got)
			}
		})
	}
}

func TestDecodeOutcomeSurvivesDamage(t *testing.T) {
	form := Outcome{Err: errors.Join(context.Canceled, &vaultproc.PeerError{PID: 1, Err: vaultproc.ErrVersion},
		&provider.Error{Original: &provider.Original{Entries: []provider.OriginalEntry{{Code: "c"}}}})}.Encode(nil)
	for i := range form {
		if got := DecodeOutcome(form[:i]); got.Err != errUnreadableOutcome {
			t.Fatalf("cut after %d bytes = %+v", i, got)
		}
		for _, b := range []byte(`0"{}[],x`) {
			damaged := bytes.Clone(form)
			damaged[i] = b
			if DecodeOutcome(damaged).Err == nil {
				t.Fatalf("a failure became a success: %s", damaged)
			}
		}
	}
}
