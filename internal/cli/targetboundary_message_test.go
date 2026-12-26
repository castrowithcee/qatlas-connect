package cli

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

var tomorrow = time.Now().UTC().AddDate(0, 0, 1)

var boundaryChat = &boundaryProvider{baseURL: "https://example.kchat.infomaniak.com",
	answers: []boundaryAnswer{
		replyTo(`GET \S+/channels/(abc123gone\w+)( |$)`, `{"id":"$1","team_id":"abc123team0000000000000000",`+
			`"type":"O","name":"support","delete_at":9}`),
		replyTo(`GET \S+/channels/(\w+)( |$)`, `{"id":"$1","team_id":"abc123team0000000000000000","type":"O",`+
			`"name":"support","display_name":"Support"}`),
		replyTo(`GET \S+/posts/(\w+)( |$)`, `{"id":"$1","channel_id":"abc123chan0000000000000000",`+
			`"user_id":"abc123user0000000000000000","message":"x"}`),
		replyTo(`GET \S+/(hooks/incoming|hooks/outgoing|commands)/(\w+)( |$)`, `{"id":"$2",`+
			`"team_id":"abc123team0000000000000000","channel_id":"abc123chan0000000000000000"}`),
		replyTo(`GET \S+/users/me/teams`, `[{"id":"abc123team0000000000000000"}]`),
		replyTo(`GET \S+/users/me( |$)`, `{"id":"abc123user0000000000000000","username":"example"}`),
	},
	fix: map[string]string{
		"infomaniak.chat.channels.restore": `{"channel_id":"abc123gone0000000000000000"}`,
		"infomaniak.chat.messages.remind":  fmt.Sprintf(`{"target_time":%q}`, tomorrow.Format(time.RFC3339)),
	},
	cases: []boundaryCase{{name: "team", targets: []string{"team/boundaryteam00000000000000"},
		control: []string{"team/abc123team0000000000000000"}, marks: []string{"boundaryteam"}}}}

var boundaryDrive = &boundaryProvider{answers: []boundaryAnswer{replyTo(`GET \S+/drive/(\d+)( |$)`,
	`{"result":"success","data":{"id":$1,"name":"Other","account_id":1}}`)}, cases: []boundaryCase{
	{name: "account", targets: []string{"account/990001"}, control: []string{"account/1"}, marks: []string{"990001"}},
	{name: "drive", targets: []string{"account/1", "drive/990002"}, control: []string{"account/1"},
		marks: []string{"990002"}},
}}

// boundaryMail binds a folder or, for the tools that name none, a sender other than the mailbox itself.
var boundaryMail = &boundaryProvider{single: true, cases: []boundaryCase{
	{name: "folder", targets: []string{"mailbox/boundary@example.com", "folder/Boundary"},
		control: []string{"mailbox/boundary@example.com"}, skip: boundaryMailComposers},
	{name: "sender", targets: []string{"mailbox/boundary@example.com", "sender/other@example.com"},
		control: []string{"mailbox/boundary@example.com"}, only: boundaryMailComposers},
}}

var boundaryMailComposers = []string{"infomaniak.mail.drafts.create", "infomaniak.mail.messages.send"}

// boundaryOtherMail is boundaryMail for the provider whose servers the service names.
var boundaryOtherMail = &boundaryProvider{single: true,
	addresses: map[string]string{"receive": "imaps://imap.boundary.example.com:993",
		"send": "smtps://smtp.boundary.example.com:465"},
	cases: []boundaryCase{
		{name: "folder", targets: []string{"mailbox/boundary@example.com", "folder/Boundary"},
			control: []string{"mailbox/boundary@example.com"}, skip: boundaryOtherComposers},
		{name: "sender", targets: []string{"mailbox/boundary@example.com", "sender/other@example.com"},
			control: []string{"mailbox/boundary@example.com"}, only: boundaryOtherComposers},
	}}

var boundaryOtherComposers = []string{"mail.drafts.create", "mail.messages.send"}

const boundaryBotToken = "990009:synthetic_bot_value_for_tests"

var telegramBoundaryControl = []string{"42", "bot", "business/outsideconnection"}

// boundaryTelegram replaces the placeholders of the examples by references the bot itself would have issued.
var boundaryTelegram = &boundaryProvider{secrets: map[string]string{"bot-token": boundaryBotToken},
	fix: map[string]string{
		"telegram.commands.delete": `{"scope":"chat","chat":"42"}`,
		"telegram.commands.set":    `{"scope":"chat","chat":"42"}`,
	},
	prepare: func(_ int64, arguments map[string]any) {
		walkStrings(arguments, func(name, value string) string {
			switch {
			case name == "business", name == "from_business":
				return "outsideconnection"
			case name == "callback_ref":
				return telegramReference(2, "42")
			case name == "inline_ref":
				return telegramReference(4, "bot")
			case name == "join_request_ref":
				return telegramReference(5, "bot")
			case strings.HasSuffix(name, "file_ref"):
				return telegramReference(1, "bot")
			case name == "from_chat":
				return "42"
			}
			return value
		})
		if _, ok := arguments["business"]; ok && arguments["chat"] != nil {
			arguments["chat"] = telegramReference(6, "business/outsideconnection")
		}
	},
	cases: []boundaryCase{
		{name: "chat", targets: []string{"990002", "business/boundary"}, control: telegramBoundaryControl,
			marks: []string{"990002"}, outside: []string{`"42"`}, set: map[string]any{"chat": "42"}},
		{name: "bot", targets: []string{"990002", "business/boundary"}, control: telegramBoundaryControl,
			marks: []string{"990002", "boundary"}, without: []string{"chat"}},
	}}

// telegramReference signs an identifier the way the provider does, so a reference is refused for its target
// and not for its form. A change of the format shows as tools that are no longer checked.
func telegramReference(kind byte, binding string) string {
	const id = "701"
	signed := binary.BigEndian.AppendUint16([]byte{kind}, uint16(len(binding)))
	signed = binary.BigEndian.AppendUint16(append(signed, binding...), uint16(len(id)))
	signed = append(signed, id...)
	const label = "qatlas-connect telegram reference key v1"
	key, err := hkdf.Key(sha256.New, []byte(boundaryBotToken), nil, label, sha256.Size)
	if err != nil {
		panic(err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(signed)
	return base64.RawURLEncoding.EncodeToString(append(signed, mac.Sum(nil)...))
}
