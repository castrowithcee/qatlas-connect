package n8n

import (
	"encoding/json"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// The optional properties of a new credential beyond its name, type, data, and project.

const (
	// maxCredentialIDLength and maxCredentialDescriptionLength are the limits of n8n's createCredential.
	maxCredentialIDLength          = 16
	maxCredentialDescriptionLength = 512
)

var credentialDetailProperties = `"credential_id":{"type":"string","minLength":1,"maxLength":` +
	strconv.Itoa(maxCredentialIDLength) + `,"pattern":"^[A-Za-z0-9_-]+$"},` +
	`"description":{"anyOf":[{"type":"string","maxLength":` + strconv.Itoa(maxCredentialDescriptionLength) +
	`},{"type":"null"}]},"is_resolvable":{"type":"boolean"}`

var credentialDetailArguments = []capability.Argument{
	{Name: "credential_id", Description: "Own identifier of the new credential, 1 to " +
		strconv.Itoa(maxCredentialIDLength) + " letters, digits, '_' or '-'; it must be unused, n8n refuses a taken " +
		"one and creates nothing. Omitted, n8n generates one"},
	{Name: "description", Description: "Plain text, up to " + strconv.Itoa(maxCredentialDescriptionLength) +
		" characters; n8n saves a blank value or null as none. Put no secret into it"},
	{Name: "is_resolvable", Description: "Whether the credential has resolvable fields"},
}

// credentialDetails are decoded with the other change arguments; only credentials.create reads them.
type credentialDetails struct {
	Description  json.RawMessage `json:"description"`
	IsResolvable *bool           `json:"is_resolvable"`
}

// checkCreateContent checks the plain data and the optional properties of a new credential, without ever
// quoting a value.
func checkCreateContent(input credentialChangeArguments) error {
	if id := input.CredentialID; id != "" && (len(id) > maxCredentialIDLength || !validTargetID(id)) {
		return invalidRequest("credential_id must be 1 to " + strconv.Itoa(maxCredentialIDLength) +
			" letters, digits, '_' or '-'")
	}
	if len(input.Description) > 0 && string(input.Description) != "null" {
		var text string
		if json.Unmarshal(input.Description, &text) != nil ||
			utf8.RuneCountInString(text) > maxCredentialDescriptionLength || hasControlCharacter(text) {
			return invalidRequest("description must be null or text of at most " +
				strconv.Itoa(maxCredentialDescriptionLength) + " characters without control characters")
		}
	}
	return checkCredentialData(input.Data)
}

// hasControlCharacter reports a control character other than a line break or a tab.
func hasControlCharacter(text string) bool {
	for _, r := range text {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return true
		}
	}
	return false
}

// createBody is the request body of a new credential; an argument the caller left out is not sent.
func (input credentialChangeArguments) createBody(name string, data map[string]any) map[string]any {
	body := map[string]any{"name": name, "type": input.CredentialType, "data": data}
	if input.ProjectID != "" {
		body["projectId"] = input.ProjectID
	}
	if input.CredentialID != "" {
		body["id"] = input.CredentialID
	}
	if len(input.Description) > 0 {
		body["description"] = input.Description
	}
	if input.IsResolvable != nil {
		body["isResolvable"] = *input.IsResolvable
	}
	return body
}
