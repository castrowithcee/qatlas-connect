package twentycrm

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// The REST API of Twenty accepts an input member it does not know and creates the object without it. The answer
// of the one create request tells which members the instance has: their key is there, whatever its value.

const ignoredNote = " An older Twenty creates without an argument it is too old for; the result names it in ignored."

var ignoredField = capability.Field{Name: "ignored", Description: "Arguments this Twenty instance is too old for: " +
	"the object was created without them"}

// withIgnored adds the optional member ignored to the output schema of a creating tool.
func withIgnored(schema string) json.RawMessage {
	return json.RawMessage(strings.Replace(schema, `"properties":{`,
		`"properties":{"ignored":{"type":"array","items":{"type":"string"}},`, 1))
}

// ignoredArguments names the arguments whose member was sent and is absent from the answer. versioned maps each
// member of the request that needs a minimum Twenty version to its argument.
func ignoredArguments(sent any, answer json.RawMessage, versioned map[string]string) []string {
	var request, created map[string]json.RawMessage
	encoded, err := json.Marshal(sent)
	if err != nil || json.Unmarshal(encoded, &request) != nil || json.Unmarshal(answer, &created) != nil {
		return nil
	}
	var ignored []string
	for member, argument := range versioned {
		_, given := request[member]
		if _, known := created[member]; given && !known {
			ignored = append(ignored, argument)
		}
	}
	slices.Sort(ignored)
	return ignored
}
