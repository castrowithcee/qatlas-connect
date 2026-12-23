package application

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// Outcome is everything one Invoke leaves to its caller. Encode and DecodeOutcome carry it to another
// process, where every surface prints exactly what it would have printed in the first one: codes, texts,
// types, and the order in which errors wrap each other stay the same.
type Outcome struct {
	Response InvokeResponse
	// Err is set where the call failed; Response is then left out.
	Err error
	// Audit holds what the call wrote to the writer of SetAudit, audit events and warnings alike.
	Audit []byte
}

// errUnreadableOutcome takes the place of an outcome that did not arrive whole.
var errUnreadableOutcome = errors.New("the result of the call could not be read; the call may have changed " +
	"data, read the current state before repeating it")

// withheldText replaces the text of an unknown error that the message of the whole failure does not show.
const withheldText = "an error without a public description"

type outcomeForm struct {
	Response json.RawMessage `json:"response,omitempty"`
	Error    *errorForm      `json:"error,omitempty"`
	Audit    string          `json:"audit,omitempty"`
}

// errorForm is one error of a tree. Kind is a key of errorTypes or one of the kinds below.
type errorForm struct {
	Kind   string          `json:"kind"`
	Text   string          `json:"text"`
	Is     []string        `json:"is,omitempty"`
	Fields json.RawMessage `json:"fields,omitempty"`
	Causes []errorForm     `json:"causes,omitempty"`
}

const (
	kindSentinel = "sentinel" // Text is the name in sentinels
	kindWrap     = "wrap"     // any other error, with at most one cause
	kindJoin     = "join"     // any other error, with a list of causes
)

// Encode returns the transferable form of o. Known secrets are replaced in every text of the error and in
// the audit lines before they are encoded. The response stays as it is: Invoke redacted the result, and the
// surfaces print the names beside it unchanged.
func (o Outcome) Encode(redactor *redact.Redactor) []byte {
	clean := func(s string) string {
		if redactor == nil {
			return s
		}
		return redactor.Apply(s)
	}
	form := outcomeForm{Audit: carry(clean(string(o.Audit)))}
	failure := o.Err
	if failure == nil {
		response, err := marshalAsIs(o.Response)
		if err != nil {
			failure = errUnreadableOutcome
		}
		form.Response = response
	}
	if failure != nil {
		encoded := errorEncoder{clean: clean, shown: clean(failure.Error())}.form(failure)
		form.Error = &encoded
	}
	// The form holds strings and JSON encoded above, so encoding it cannot fail.
	data, _ := marshalAsIs(form)
	return data
}

// marshalAsIs encodes value without escaping HTML, which would rewrite the bytes of the result it holds.
func marshalAsIs(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), err
}

// DecodeOutcome is the reverse of Encode. Input that is not a complete outcome this program knows ends as a
// general failure, never as a success.
func DecodeOutcome(data []byte) Outcome {
	var form outcomeForm
	if !decodeStrict(data, &form) {
		return Outcome{Err: errUnreadableOutcome}
	}
	audit, ok := uncarry(form.Audit)
	if !ok {
		return Outcome{Err: errUnreadableOutcome}
	}
	var outcome Outcome
	if audit != "" {
		outcome.Audit = []byte(audit)
	}
	switch {
	case form.Error != nil && form.Response == nil:
		outcome.Err, ok = form.Error.decode()
	case form.Error == nil:
		ok = decodeComplete(form.Response, &outcome.Response)
	default:
		ok = false
	}
	if !ok {
		outcome.Response, outcome.Err = InvokeResponse{}, errUnreadableOutcome
	}
	return outcome
}

// errorEncoder encodes the errors of one failure. shown is its whole redacted message.
type errorEncoder struct {
	clean func(string) string
	shown string
}

func (e errorEncoder) form(err error) errorForm {
	for _, s := range sentinels {
		if err == s.err {
			return errorForm{Kind: kindSentinel, Text: s.name}
		}
	}
	text := e.clean(err.Error())
	if form, ok := e.typedForm(err); ok {
		form.Text = carry(text)
		return form
	}
	form := errorForm{Kind: kindWrap, Text: withheldText}
	if strings.Contains(e.shown, text) {
		form.Text = carry(text)
	}
	if matcher, ok := err.(interface{ Is(error) bool }); ok {
		for _, s := range sentinels {
			if matcher.Is(s.err) {
				form.Is = append(form.Is, s.name)
			}
		}
	}
	var causes []error
	switch wrapper := err.(type) {
	case interface{ Unwrap() []error }:
		form.Kind, causes = kindJoin, wrapper.Unwrap()
	case interface{ Unwrap() error }:
		causes = []error{wrapper.Unwrap()}
	}
	for _, cause := range causes {
		if cause != nil {
			form.Causes = append(form.Causes, e.form(cause))
		}
	}
	return form
}

// typedForm encodes an error of errorTypes by its fields and reports whether err is one.
func (e errorEncoder) typedForm(err error) (errorForm, bool) {
	value := reflect.ValueOf(err)
	if value.Kind() != reflect.Pointer {
		return errorForm{}, false
	}
	typ := value.Type().Elem()
	if errorTypes[typ.String()] != typ {
		return errorForm{}, false
	}
	fields, marshalErr := json.Marshal(mapText(value.Elem(), func(s string) string {
		return carry(e.clean(s))
	}).Interface())
	if marshalErr != nil {
		return errorForm{}, false
	}
	form := errorForm{Kind: typ.String(), Fields: fields}
	if i := causeField(typ); i >= 0 {
		if cause, ok := value.Elem().Field(i).Interface().(error); ok {
			form.Causes = []errorForm{e.form(cause)}
		}
	}
	return form, true
}

func (f errorForm) decode() (error, bool) {
	if f.Kind == kindSentinel {
		err := sentinelNamed(f.Text)
		return err, err != nil && f.Fields == nil && len(f.Is) == 0 && len(f.Causes) == 0
	}
	text, ok := uncarry(f.Text)
	if !ok {
		return nil, false
	}
	causes := make([]error, len(f.Causes))
	for i, cause := range f.Causes {
		if causes[i], ok = cause.decode(); !ok {
			return nil, false
		}
	}
	if typ, known := errorTypes[f.Kind]; known {
		return decodeTyped(typ, f.Fields, text, causes)
	}
	told := toldError{text: text}
	for _, name := range f.Is {
		matched := sentinelNamed(name)
		if matched == nil {
			return nil, false
		}
		told.is = append(told.is, matched)
	}
	switch {
	case f.Fields != nil:
		return nil, false
	case f.Kind == kindJoin:
		return &joinedError{told, causes}, true
	case f.Kind == kindWrap && len(causes) <= 1:
		return &wrappedError{told, append(causes, nil)[0]}, true
	}
	return nil, false
}

// decodeTyped builds the error of type typ. text is its message in the process it comes from; where this
// process would word it differently, because a message can depend on the running program, text wins.
func decodeTyped(typ reflect.Type, fields json.RawMessage, text string, causes []error) (err error, ok bool) {
	// The fields come from outside this process, and an Error method may rely on ones they leave empty.
	defer func() {
		if recover() != nil {
			err, ok = nil, false
		}
	}()
	value := reflect.New(typ)
	if !decodeComplete(fields, value.Interface()) {
		return nil, false
	}
	intact := true
	value.Elem().Set(mapText(value.Elem(), func(s string) string {
		s, valid := uncarry(s)
		intact = intact && valid
		return s
	}))
	if len(causes) > 0 {
		i := causeField(typ)
		if i < 0 || len(causes) > 1 {
			return nil, false
		}
		value.Elem().Field(i).Set(reflect.ValueOf(causes[0]))
	}
	err = value.Interface().(error)
	if err.Error() != text {
		err = &wrappedError{toldError{text: text}, err}
	}
	return err, intact
}

// toldError is an error known only by its text and the sentinels it matches by itself.
type toldError struct {
	text string
	is   []error
}

func (e *toldError) Error() string        { return e.text }
func (e *toldError) Is(target error) bool { return slices.Contains(e.is, target) }

type wrappedError struct {
	toldError
	cause error
}

func (e *wrappedError) Unwrap() error { return e.cause }

type joinedError struct {
	toldError
	causes []error
}

func (e *joinedError) Unwrap() []error { return e.causes }

// causeField is the index of the field of typ that holds an error, or -1.
func causeField(typ reflect.Type) int {
	for i := range typ.NumField() {
		if typ.Field(i).Type == reflect.TypeFor[error]() {
			return i
		}
	}
	return -1
}

// mapText returns a deep copy of value with f applied to every string in it and without the errors it holds.
// A named string type stays as it is: it holds a constant of the program, such as the class a code follows
// from, never text.
func mapText(value reflect.Value, f func(string) string) reflect.Value {
	switch value.Kind() {
	case reflect.String:
		if value.Type() == reflect.TypeFor[string]() {
			return reflect.ValueOf(f(value.String()))
		}
	case reflect.Interface:
		return reflect.Zero(value.Type())
	case reflect.Pointer:
		if !value.IsNil() {
			copied := reflect.New(value.Type().Elem())
			copied.Elem().Set(mapText(value.Elem(), f))
			return copied
		}
	case reflect.Slice:
		if !value.IsNil() {
			copied := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
			for i := range value.Len() {
				copied.Index(i).Set(mapText(value.Index(i), f))
			}
			return copied
		}
	case reflect.Struct:
		copied := reflect.New(value.Type()).Elem()
		for i := range value.NumField() {
			copied.Field(i).Set(mapText(value.Field(i), f))
		}
		return copied
	}
	return value
}

// bytesMark leads a text carried as base64: JSON would replace the bytes of a text that is not UTF-8.
const bytesMark = "\x00base64:"

func carry(s string) string {
	if utf8.ValidString(s) && !strings.HasPrefix(s, bytesMark) {
		return s
	}
	return bytesMark + base64.StdEncoding.EncodeToString([]byte(s))
}

func uncarry(s string) (string, bool) {
	encoded, marked := strings.CutPrefix(s, bytesMark)
	if !marked {
		return s, true
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	return string(decoded), err == nil
}

// decodeStrict decodes data, which must be exactly one JSON value without unknown members, into target.
func decodeStrict(data []byte, target any) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil {
		return false
	}
	_, err := decoder.Token()
	return errors.Is(err, io.EOF)
}

// decodeComplete is decodeStrict for a pointer to a struct whose every field must be present.
func decodeComplete(data []byte, target any) bool {
	var members map[string]json.RawMessage
	typ := reflect.TypeOf(target).Elem()
	if json.Unmarshal(data, &members) != nil || len(members) != typ.NumField() {
		return false
	}
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name == "" {
			name = typ.Field(i).Name
		}
		if _, ok := members[name]; !ok {
			return false
		}
	}
	return decodeStrict(data, target)
}
