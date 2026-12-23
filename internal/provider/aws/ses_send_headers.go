package aws

import (
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// sesReservedHeaders are the headers a send does not take from its headers list, with the arguments that set
// them.
var sesReservedHeaders = map[string]string{
	"from":        "from_email_address",
	"sender":      "from_email_address",
	"to":          "destination.to_addresses",
	"cc":          "destination.cc_addresses",
	"bcc":         "destination.bcc_addresses",
	"reply-to":    "reply_to_addresses",
	"return-path": "feedback_forwarding_email_address",
	"subject":     "the subject of the content or of the template",
}

// checkSESHeaders refuses a reserved header in every headers list of a send, so none gets past the checked
// argument it belongs to.
func checkSESHeaders(args map[string]any) error {
	lists := map[string]any{}
	for _, path := range [][2]string{{"content", "simple"}, {"content", "template"}, {"default_content", "template"}} {
		outer, _ := args[path[0]].(map[string]any)
		inner, _ := outer[path[1]].(map[string]any)
		lists[path[0]+"."+path[1]+".headers"] = inner["headers"]
	}
	entries, _ := args["bulk_email_entries"].([]any)
	for _, e := range entries {
		entry, _ := e.(map[string]any)
		if err := checkSESHeaderList("replacement_headers", entry["replacement_headers"]); err != nil {
			return err
		}
	}
	for name, list := range lists {
		if err := checkSESHeaderList(name, list); err != nil {
			return err
		}
	}
	return nil
}

func checkSESHeaderList(name string, list any) error {
	headers, _ := list.([]any)
	for _, h := range headers {
		header, _ := h.(map[string]any)
		key, _ := header["name"].(string)
		key = strings.ToLower(key)
		if instead, reserved := sesReservedHeaders[key]; reserved {
			return &provider.InvalidRequestError{Message: name + " does not take the header " + key + "; set " + instead + " instead"}
		}
	}
	return nil
}
