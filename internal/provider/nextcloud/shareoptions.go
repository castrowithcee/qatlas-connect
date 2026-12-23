package nextcloud

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// The options only a new share takes. Of the share attributes Nextcloud knows, only the download permission
// applies to user and group shares; fileRequest and shareWith widen link and e-mail shares, which are never
// created here.
const (
	attributeScope = "permissions"
	attributeKey   = "download"

	shareAttributesSchema = `{"type":"array","minItems":1,"maxItems":1,"items":{"type":"object","properties":{` +
		`"scope":{"type":"string","enum":["permissions"]},"key":{"type":"string","enum":["download"]},` +
		`"value":{"type":"boolean"}},"required":["scope","key","value"],"additionalProperties":false}}`
)

var (
	attributesArgument = capability.Argument{Name: "attributes", Description: "Share attributes; only " +
		`[{"scope":"permissions","key":"download","value":false}], which forbids the recipient to download`}
	sendMailArgument = capability.Argument{Name: "send_mail", Description: "User shares only: true sends the " +
		"recipient an e-mail, false sends none; omitted keeps the instance default, which may send one"}
)

type shareAttribute struct {
	Scope string `json:"scope"`
	Key   string `json:"key"`
	Value *bool  `json:"value"`
}

// checkCreateOptions validates the options before any credential access or request.
func (a shareManageArguments) checkCreateOptions() error {
	if a.Attributes != nil && (len(a.Attributes) != 1 || a.Attributes[0].Scope != attributeScope ||
		a.Attributes[0].Key != attributeKey || a.Attributes[0].Value == nil) {
		return invalidChoice("attributes takes exactly one permissions/download entry with a boolean value")
	}
	if a.SendMail != nil && a.Type != shareTypeUser {
		return invalidChoice("send_mail applies to a user share only")
	}
	return nil
}

func (a shareManageArguments) setCreateOptions(form url.Values) {
	if a.Attributes != nil {
		// A slice of strings and booleans always marshals.
		encoded, _ := json.Marshal(a.Attributes)
		form.Set("attributes", string(encoded))
	}
	if a.SendMail != nil {
		form.Set("sendMail", strconv.FormatBool(*a.SendMail))
	}
}

// sharesCreateSummary names the e-mail a confirmed call asks for.
func sharesCreateSummary(raw json.RawMessage) string {
	var a shareManageArguments
	if json.Unmarshal(raw, &a) != nil || a.SendMail == nil || !*a.SendMail {
		return ""
	}
	return fmt.Sprintf("Share %q with user %q and send that user an e-mail about it", a.Path, a.ShareWith)
}
