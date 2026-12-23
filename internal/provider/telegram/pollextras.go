package telegram

import (
	"slices"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const (
	maxPollDescriptionRunes = 1024
	maxPollCountries        = 12
)

// pollExtras are the optional members of sendPoll, spelled as arguments and on the wire alike.
type pollExtras struct {
	Description            string   `json:"description,omitempty"`
	AllowsRevoting         *bool    `json:"allows_revoting,omitempty"`
	ShuffleOptions         bool     `json:"shuffle_options,omitempty"`
	AllowAddingOptions     bool     `json:"allow_adding_options,omitempty"`
	HideResultsUntilCloses bool     `json:"hide_results_until_closes,omitempty"`
	MembersOnly            bool     `json:"members_only,omitempty"`
	CountryCodes           []string `json:"country_codes,omitempty"`
	IsClosed               bool     `json:"is_closed,omitempty"`
}

// withPollExtras adds the optional poll members to the input schema and arguments of d.
func withPollExtras(d capability.Descriptor) capability.Descriptor {
	d.InputSchema = addProperties(d.InputSchema, `"description":{"type":"string","minLength":1,"maxLength":4096},`+
		`"allows_revoting":{"type":"boolean"},"shuffle_options":{"type":"boolean"},`+
		`"allow_adding_options":{"type":"boolean"},"hide_results_until_closes":{"type":"boolean"},`+
		`"members_only":{"type":"boolean"},"country_codes":{"type":"array","maxItems":12,`+
		`"items":{"type":"string","pattern":"^[A-Z]{2}$"}},"is_closed":{"type":"boolean"},`)
	d.Arguments = slices.Concat(d.Arguments, []capability.Argument{
		{Name: "description", Description: "Plain-text description of the poll, up to 1024 characters"},
		{Name: "allows_revoting", Description: "Allow changing a vote; Telegram defaults to true, for quizzes to false"},
		{Name: "shuffle_options", Description: "Show the options in random order"},
		{Name: "allow_adding_options", Description: "Allow adding options later; regular polls with is_anonymous false only"},
		{Name: "hide_results_until_closes", Description: "Show results only after the poll closes"},
		{Name: "members_only", Description: "Channels only: let only members of more than 24 hours vote"},
		{Name: "country_codes", Description: "Channels only: up to 12 ISO 3166-1 alpha-2 codes of the countries that may " +
			"vote; FT stands for anonymous numbers"},
		{Name: "is_closed", Description: "Send the poll already closed"},
	})
	return d
}

// channelOnly tells whether the poll uses a member that Telegram takes in channel chats only.
func (e pollExtras) channelOnly() bool { return e.MembersOnly || len(e.CountryCodes) > 0 }

// extraProblem checks the optional members against the poll they belong to.
func (o PollOptions) extraProblem() error {
	switch {
	case !utf8.ValidString(o.Description) || utf8.RuneCountInString(o.Description) > maxPollDescriptionRunes:
		return &provider.InvalidRequestError{Message: "the description must be at most 1024 characters"}
	case o.AllowAddingOptions && (o.Type == "quiz" || o.IsAnonymous == nil || *o.IsAnonymous):
		return &provider.InvalidRequestError{Message: "allow_adding_options needs a regular poll with is_anonymous false"}
	case len(o.CountryCodes) > maxPollCountries || slices.ContainsFunc(o.CountryCodes, badCountryCode):
		return &provider.InvalidRequestError{Message: "country_codes takes at most 12 codes of two capital letters"}
	}
	return nil
}

func badCountryCode(c string) bool {
	return len(c) != 2 || c[0] < 'A' || c[0] > 'Z' || c[1] < 'A' || c[1] > 'Z'
}

// checkPollPlace refuses channel-only members where the chat cannot be a channel: a private chat or a topic.
// It needs no credential; a bad selection is left to openSend to report.
func checkPollPlace(resolved *config.Resolved, requested string, o PollOptions) error {
	if resolved == nil || !o.channelOnly() {
		return nil
	}
	thread := o.MessageThreadID
	chat, _, err := selectThread(resolved, requested, "chat", &thread, o.ReplyToMessageID)
	if err == nil && (thread != 0 || (sendPlace{chat: chat}).private()) {
		return &provider.InvalidRequestError{Message: "members_only and country_codes are available in channel chats only"}
	}
	return nil
}
