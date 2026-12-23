package telegram

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	maxQuoteRunes    = 1024
	maxQuoteEntities = 100
	maxEffectIDBytes = 64
	// The bounds of SuggestedPostPrice and SuggestedPostParameters.
	minPostStars, maxPostStars           = 5, 100000
	minPostNanograms, maxPostNanograms   = 10000000, 10000000000000
	minPostLeadSeconds, maxPostLeadDelay = 300, 2678400
)

var quoteEntityTypes = []string{"bold", "italic", "underline", "strikethrough", "spoiler", "custom_emoji", "date_time"}

type quoteEntity struct {
	Type           string `json:"type"`
	Offset         int64  `json:"offset"`
	Length         int64  `json:"length"`
	CustomEmojiID  string `json:"custom_emoji_id,omitempty"`
	UnixTime       *int64 `json:"unix_time,omitempty"`
	DateTimeFormat string `json:"date_time_format,omitempty"`
}

// replyExtras are the members of ReplyParameters besides message_id, spelled as arguments and on the wire
// alike. chat_id is deliberately absent: a reply stays in the chat the request addresses.
type replyExtras struct {
	AllowSendingWithoutReply bool          `json:"allow_sending_without_reply,omitempty"`
	Quote                    string        `json:"quote,omitempty"`
	QuoteParseMode           string        `json:"quote_parse_mode,omitempty"`
	QuoteEntities            []quoteEntity `json:"quote_entities,omitempty"`
	QuotePosition            *int64        `json:"quote_position,omitempty"`
	ChecklistTaskID          int64         `json:"checklist_task_id,omitempty"`
}

func (r replyExtras) set() bool {
	return r.AllowSendingWithoutReply || r.Quote != "" || r.quoteOptions() || r.ChecklistTaskID != 0
}

func (r replyExtras) quoteOptions() bool {
	return r.QuoteParseMode != "" || len(r.QuoteEntities) > 0 || r.QuotePosition != nil
}

// replyTo is the reply_parameters of a request, or nil when it replies to no message.
func replyTo(messageID int64, r replyExtras) *replyParameters {
	if messageID <= 0 {
		return nil
	}
	return &replyParameters{MessageID: messageID, replyExtras: r}
}

type ephemeralArgument struct {
	ReceiverUserID int64  `json:"receiver_user_id"`
	CallbackRef    string `json:"callback_ref"`
}

type suggestedPrice struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

type suggestedPost struct {
	Price    *suggestedPrice `json:"price,omitempty"`
	SendDate int64           `json:"send_date,omitempty"`
}

// sendExtras are the options several send tools share. The keyboard stays in the options of each tool, since
// messages.send already had it.
type sendExtras struct {
	DirectMessagesTopicID int64              `json:"direct_messages_topic_id"`
	Ephemeral             *ephemeralArgument `json:"ephemeral_message_parameters"`
	MessageEffectID       string             `json:"message_effect_id"`
	SuggestedPost         *suggestedPost     `json:"suggested_post_parameters"`
	replyExtras

	// callback is the parsed callback_ref, set by check and verified by the client.
	callback *parsedRef
}

// sendPlace is where a request goes, as far as it is known before the credential.
type sendPlace struct {
	chat, binding string
	thread, reply int64
}

// private and group tell the chat type a chat spelling proves; an @username proves neither.
func (p sendPlace) private() bool {
	id, err := strconv.ParseInt(p.chat, 10, 64)
	return err == nil && id > 0
}

func (p sendPlace) group() bool { return strings.HasPrefix(p.chat, "-") }

// refuse reports arguments that no request can be made of.
func refuse(message string) error { return &provider.InvalidRequestError{Message: message} }

// check runs every test of the shared options that needs neither the credential nor the network.
func (e *sendExtras) check(resolved *config.Resolved, p sendPlace, k keyboard) error {
	for _, message := range []string{validateKeyboard(k), e.replyProblem(p), e.chatProblem(p),
		e.postProblem(time.Now().Unix())} {
		if message != "" {
			return refuse(message)
		}
	}
	return e.checkEphemeral(resolved, p)
}

func (e *sendExtras) replyProblem(p sendPlace) string {
	switch {
	case e.set() && p.reply <= 0:
		return "the quote and reply options need reply_to_message_id"
	case e.quoteOptions() && e.Quote == "":
		return "quote_parse_mode, quote_entities, and quote_position need quote"
	case !utf8.ValidString(e.Quote) || utf8.RuneCountInString(e.Quote) > maxQuoteRunes:
		return "quote must be at most 1024 characters"
	case !validParseMode(e.QuoteParseMode):
		return "the parse mode of the quote is not supported"
	case e.QuoteParseMode != "" && len(e.QuoteEntities) > 0:
		return "quote_parse_mode and quote_entities cannot be combined"
	case e.QuotePosition != nil && *e.QuotePosition < 0, e.ChecklistTaskID < 0:
		return "quote_position and checklist_task_id must not be negative"
	case len(e.QuoteEntities) > maxQuoteEntities || slices.ContainsFunc(e.QuoteEntities, badQuoteEntity):
		return "quote_entities holds an entity a quote cannot carry"
	}
	return ""
}

func badQuoteEntity(q quoteEntity) bool {
	return !slices.Contains(quoteEntityTypes, q.Type) || q.Offset < 0 || q.Length < 1 ||
		(q.Type == "custom_emoji") != customEmojiID.MatchString(q.CustomEmojiID)
}

func (e *sendExtras) chatProblem(p sendPlace) string {
	switch {
	case len(e.MessageEffectID) > maxEffectIDBytes || !utf8.ValidString(e.MessageEffectID):
		return "message_effect_id is not valid"
	case e.MessageEffectID != "" && p.group():
		return "message_effect_id is available in private chats only"
	case e.DirectMessagesTopicID < 0:
		return "direct_messages_topic_id must be positive"
	case e.DirectMessagesTopicID > 0 && p.thread != 0:
		return "direct_messages_topic_id and message_thread_id cannot be combined"
	case (e.DirectMessagesTopicID > 0 || e.SuggestedPost != nil) && p.private():
		return "a private chat is not a channel direct messages chat"
	}
	return ""
}

func (e *sendExtras) postProblem(now int64) string {
	post := e.SuggestedPost
	if post == nil {
		return ""
	}
	if price := post.Price; price != nil {
		stars := price.Currency == "XTR" && price.Amount >= minPostStars && price.Amount <= maxPostStars
		ton := price.Currency == "TON" && price.Amount >= minPostNanograms && price.Amount <= maxPostNanograms
		if !stars && !ton {
			return "the suggested post price is outside the range of XTR or TON"
		}
	}
	if post.SendDate != 0 && (post.SendDate < now+minPostLeadSeconds || post.SendDate > now+maxPostLeadDelay) {
		return "send_date must be from 300 seconds through 30 days in the future"
	}
	return ""
}

func (e *sendExtras) checkEphemeral(resolved *config.Resolved, p sendPlace) error {
	arguments := e.Ephemeral
	if arguments == nil {
		return nil
	}
	switch {
	case arguments.ReceiverUserID < 0 || (arguments.ReceiverUserID == 0 && arguments.CallbackRef == ""):
		return refuse("ephemeral_message_parameters needs a positive receiver_user_id or a callback_ref")
	case e.Quote != "" || e.AllowSendingWithoutReply:
		return refuse("an ephemeral message takes no quote and no allow_sending_without_reply")
	case arguments.CallbackRef == "":
		return nil
	case e.DirectMessagesTopicID != 0:
		return refuse("callback_ref is not available in channel direct messages chats")
	}
	parsed, err := parseRef(resolved, refCallback, arguments.CallbackRef)
	if err != nil {
		return err
	}
	// Without receiver_user_id Telegram ignores chat_id, so the press must belong to the selected chat.
	if parsed.binding != p.binding {
		return refuse("the reference does not belong to the selected chat")
	}
	e.callback = &parsed
	return nil
}

// openSend is openThread for a send with shared options, which are checked between selection and credential.
func openSend(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
	requested string, thread *int64, reply int64, e *sendExtras, k keyboard,
	httpClient *http.Client) (*Client, error) {
	if resolved == nil {
		return nil, providerError("open", "no connection was selected")
	}
	chat, binding, err := selectThread(resolved, requested, "chat", thread, reply)
	if err != nil {
		return nil, err
	}
	if err := e.check(resolved, sendPlace{chat, binding, *thread, reply}, k); err != nil {
		return nil, err
	}
	return openSelected(ctx, resolved, secrets, red, chat, binding, httpClient)
}
