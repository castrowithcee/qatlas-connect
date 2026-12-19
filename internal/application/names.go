package application

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// Bounds of a message that names what the caller got wrong, so neither a long name nor a tool with many
// arguments floods it.
const (
	maxNameRunes    = 64
	maxUnknownNames = 10
	maxListedNames  = 40
	maxArgumentForm = 60
	minAbbreviation = 3
)

// validateArguments checks the arguments of one call: first the names of the top level, so a refusal names
// every wrong one together with the valid ones, then the whole input schema. No message quotes a value.
func validateArguments(descriptor capability.Descriptor, raw json.RawMessage) error {
	if err := checkArgumentNames(descriptor, raw); err != nil {
		return err
	}
	if err := ValidateJSON(descriptor.InputSchema, raw); err != nil {
		return &InvalidRequestError{Message: err.Error()}
	}
	return nil
}

// checkArgumentNames refuses the top-level names the input schema neither declares nor leaves open. What is
// no object is left to the schema check.
func checkArgumentNames(descriptor capability.Descriptor, raw json.RawMessage) error {
	var given map[string]json.RawMessage
	if json.Unmarshal(raw, &given) != nil {
		return nil
	}
	var top struct {
		Additional json.RawMessage `json:"additionalProperties"`
	}
	if json.Unmarshal(descriptor.InputSchema, &top) != nil || string(top.Additional) != "false" {
		return nil
	}
	schema := parseSchema(descriptor.InputSchema)
	var unknown []string
	for name := range given {
		if _, ok := schema.Properties[name]; !ok {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)

	var order []string
	for _, argument := range descriptor.Arguments {
		order = append(order, argument.Name)
	}
	valid := memberOrder(schema, order)
	message := "unknown argument "
	if len(unknown) > 1 {
		message = "unknown arguments "
	}
	described := make([]string, len(unknown))
	for i, name := range unknown {
		if i < maxUnknownNames {
			described[i] = quoteName(name) + DidYouMean(Suggest(name, valid))
		}
	}
	message += joinNames(described, maxUnknownNames)
	if len(valid) == 0 {
		return &InvalidRequestError{Message: message + "; " + descriptor.ID + " takes no arguments"}
	}
	return &InvalidRequestError{Message: message + "; valid arguments: " +
		joinNames(argumentList(schema, valid), maxListedNames)}
}

// argumentList writes the arguments of schema as name:form, the required ones first and marked.
func argumentList(schema schemaNode, names []string) []string {
	var required, optional []string
	for _, name := range names {
		text := name
		if form := schema.Properties[name].form(); form != "" && len(form) <= maxArgumentForm {
			text += ":" + form
		}
		if contains(schema.Required, name) {
			required = append(required, text+" (required)")
		} else {
			optional = append(optional, text)
		}
	}
	return append(required, optional...)
}

// joinNames lists at most limit names and counts the rest.
func joinNames(names []string, limit int) string {
	if len(names) > limit {
		names = append(slices.Clone(names[:limit]), fmt.Sprintf("%d more", len(names)-limit))
	}
	return strings.Join(names, ", ")
}

// quoteName writes a name the caller sent: bounded, and with every control character escaped.
func quoteName(name string) string {
	if utf8.RuneCountInString(name) > maxNameRunes {
		name = string([]rune(name)[:maxNameRunes]) + "..."
	}
	return fmt.Sprintf("%q", name)
}

// Suggest returns the one candidate that name most likely means, or "" when none or more than one fits: the
// nearest within a third of the name's length in edits, else the one whose words are part of the name's or
// the other way round, else the same with abbreviated words, such as repo for repository. The candidates are
// names of the registry or the local configuration, never a value.
func Suggest(name string, candidates []string) string {
	if slices.Contains(candidates, name) || utf8.RuneCountInString(name) > maxNameRunes {
		return ""
	}
	if near := nearest(name, candidates); len(near) > 0 {
		return only(near)
	}
	asked := nameWords(name)
	for _, same := range []func(a, b string) bool{
		func(a, b string) bool { return a == b }, abbreviates,
	} {
		var found []string
		for _, candidate := range candidates {
			words := nameWords(candidate)
			if containsWords(asked, words, same) || containsWords(words, asked, same) {
				found = append(found, candidate)
			}
		}
		if len(found) > 0 {
			return only(found)
		}
	}
	return ""
}

// nearest returns every candidate at the smallest edit distance a typing mistake explains.
func nearest(name string, candidates []string) []string {
	var found []string
	name = strings.ToLower(name)
	length := utf8.RuneCountInString(name)
	best := max(1, length/3)
	for _, candidate := range candidates {
		candidateLength := utf8.RuneCountInString(candidate)
		if max(length-candidateLength, candidateLength-length) > best {
			continue
		}
		distance := editDistance(name, strings.ToLower(candidate))
		if distance < best {
			best, found = distance, nil
		}
		if distance == best {
			found = append(found, candidate)
		}
	}
	return found
}

func only(names []string) string {
	if len(names) != 1 {
		return ""
	}
	return names[0]
}

// nameWords splits a name into its lower-case words, at every other character and at a capital that follows
// a small letter.
func nameWords(name string) []string {
	var spaced strings.Builder
	var previous rune
	for _, r := range name {
		if unicode.IsUpper(r) && unicode.IsLower(previous) {
			spaced.WriteByte(' ')
		}
		spaced.WriteRune(unicode.ToLower(r))
		previous = r
	}
	return strings.FieldsFunc(spaced.String(), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// containsWords reports whether part occurs in words as a run.
func containsWords(words, part []string, same func(a, b string) bool) bool {
	if len(part) == 0 {
		return false
	}
	for start := 0; start+len(part) <= len(words); start++ {
		if slices.EqualFunc(words[start:start+len(part)], part, same) {
			return true
		}
	}
	return false
}

func abbreviates(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return len(a) >= minAbbreviation && strings.HasPrefix(b, a)
}
