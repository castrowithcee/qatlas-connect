package imapsmtp

import (
	"testing"
)

// The checks of checkQuery hold even where the schema does not catch the value.
func TestCheckQueryRefusesWhatTheSchemaAllows(t *testing.T) {
	bound, err := parseScope([]string{"mailbox/box@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	empty, tab, name := "", "a\tb", "X"
	for name, input := range map[string]messagesArguments{
		"empty to":   {Folder: "INBOX", searchArguments: searchArguments{To: &empty}},
		"tab":        {Folder: "INBOX", searchArguments: searchArguments{Text: &tab}},
		"bad header": {Folder: "INBOX", searchArguments: searchArguments{Header: []headerArgument{{Name: "a:b"}}}},
		"keyword":    {Folder: "INBOX", searchArguments: searchArguments{Keyword: []string{`\Seen`}}},
	} {
		if _, err := bound.checkQuery(input); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := bound.checkQuery(messagesArguments{Folder: "INBOX",
		searchArguments: searchArguments{Header: []headerArgument{{Name: name, Value: ""}}}}); err != nil {
		t.Errorf("an empty header value is valid: %v", err)
	}
}
