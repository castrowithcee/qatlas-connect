package imapsmtp

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Bounds of one messages.list request and answer.
const (
	DefaultLimit = 25
	MaxLimit     = 100
	// MaxUIDWindow bounds the UID range of a request that names both ends.
	MaxUIDWindow = 10000

	MaxSubject       = 256
	maxName          = 128
	maxFromAddresses = 10
	maxToAddresses   = 20
	// MaxEnvelopeAddresses bounds Sender, Reply-To, Cc, and Bcc; MaxInReplyTo the In-Reply-To message IDs.
	MaxEnvelopeAddresses = 20
	MaxInReplyTo         = 20
	maxFlags             = 20
	maxFlagText          = 64
	dateLayout           = "2006-01-02"
)

// Address is one envelope address.
type Address struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}

// Message is the envelope of one message and nothing else.
type Message struct {
	UID     uint32    `json:"uid"`
	Date    string    `json:"date,omitempty"`
	From    []Address `json:"from"`
	To      []Address `json:"to"`
	Subject string    `json:"subject"`
	Flags   []string  `json:"flags"`
	Size    int64     `json:"size"`

	Sender             []Address `json:"sender,omitempty"`
	SenderTruncated    bool      `json:"sender_truncated,omitempty"`
	ReplyTo            []Address `json:"reply_to,omitempty"`
	ReplyToTruncated   bool      `json:"reply_to_truncated,omitempty"`
	Cc                 []Address `json:"cc,omitempty"`
	CcTruncated        bool      `json:"cc_truncated,omitempty"`
	Bcc                []Address `json:"bcc,omitempty"`
	BccTruncated       bool      `json:"bcc_truncated,omitempty"`
	InReplyTo          []string  `json:"in_reply_to,omitempty"`
	InReplyToTruncated bool      `json:"in_reply_to_truncated,omitempty"`
	InternalDate       string    `json:"internal_date,omitempty"`
	MessageID          string    `json:"message_id,omitempty"`
}

// MessagesPage is one folder listing. UIDs are valid only with Folder and UIDValidity.
type MessagesPage struct {
	Folder      string    `json:"folder"`
	UIDValidity uint32    `json:"uidvalidity"`
	Messages    []Message `json:"messages"`
	Count       int       `json:"count"`
	Matched     int       `json:"matched"`
	HasMore     bool      `json:"has_more"`
}

type messagesArguments struct {
	Folder      string `json:"folder"`
	Since       string `json:"since"`
	Before      string `json:"before"`
	Unread      bool   `json:"unread"`
	Sender      string `json:"sender"`
	UIDFrom     uint32 `json:"uid_from"`
	UIDTo       uint32 `json:"uid_to"`
	UIDValidity uint32 `json:"uidvalidity"`
	Limit       int    `json:"limit"`

	searchArguments
}

// query is a messages.list request after every check that needs no network access.
type query struct {
	folder      string
	since       time.Time
	before      time.Time
	unread      bool
	sender      string // lower case, empty when not given
	uidFrom     uint32
	uidTo       uint32
	uidValidity uint32
	limit       int
	// filters holds every SEARCH criterion beyond the date window, the UID window, and the senders.
	filters imap.SearchCriteria
}

func (s *Service) InvokeMessagesList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var input messagesArguments
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, provider.Fail("list messages", "the validated arguments could not be read")
	}
	// Every refusal below happens before a secret is resolved and before any connection is opened.
	bound, err := s.boundScope(resolved)
	if err != nil {
		return nil, err
	}
	q, err := bound.checkQuery(input)
	if err != nil {
		return nil, err
	}
	client, err := s.Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.ListMessages(ctx, q)
}

// checkQuery validates one request against the connection's scope without any network access.
func (s scope) checkQuery(input messagesArguments) (query, error) {
	q := query{unread: input.Unread, uidFrom: input.UIDFrom, uidTo: input.UIDTo, uidValidity: input.UIDValidity,
		limit: input.Limit}
	if !validFolderName(input.Folder) {
		return query{}, invalidRequest("folder must be one literal folder name, without wildcards or control characters")
	}
	if !s.allowsFolder(input.Folder) {
		return query{}, invalidRequest("folder is outside the targets of this connection")
	}
	q.folder = normalizeFolder(input.Folder)
	if q.limit == 0 {
		q.limit = DefaultLimit
	}
	if q.limit < 1 || q.limit > MaxLimit {
		return query{}, invalidRequest("limit is out of range")
	}
	var err error
	if q.since, q.before, err = dateWindow("since", input.Since, "before", input.Before); err != nil {
		return query{}, err
	}
	filters, err := searchFilters(input.searchArguments, q.unread, q.since, q.before)
	if err != nil {
		return query{}, err
	}
	q.filters = filters
	if !filters.Since.IsZero() {
		q.since, q.before = filters.Since, filters.Before
	}
	if input.Sender != "" {
		if !validAddress(input.Sender) {
			return query{}, invalidRequest("sender must be a plain email address")
		}
		q.sender = strings.ToLower(input.Sender)
		if !s.allowsSender(q.sender) {
			return query{}, invalidRequest("sender is outside the targets of this connection")
		}
	}
	if err := q.checkUIDWindow(); err != nil {
		return query{}, err
	}
	return q, nil
}

// checkUIDWindow validates the UID window and fills in its open start.
func (q *query) checkUIDWindow() error {
	if q.uidFrom == 0 && q.uidTo == 0 {
		if q.uidValidity != 0 {
			return invalidRequest("uidvalidity only applies together with uid_from or uid_to")
		}
		return nil
	}
	if q.uidValidity == 0 {
		return invalidRequest("uid_from and uid_to need the uidvalidity of the earlier listing")
	}
	if q.uidFrom == 0 {
		q.uidFrom = 1
	}
	if q.uidTo != 0 {
		if q.uidTo < q.uidFrom {
			return invalidRequest("uid_to must not be lower than uid_from")
		}
		if uint64(q.uidTo)-uint64(q.uidFrom)+1 > MaxUIDWindow {
			return invalidRequest("the UID window may span at most " + strconv.Itoa(MaxUIDWindow) + " UIDs")
		}
	}
	return nil
}

// dateWindow reads two dates, named in a refusal, where the first must be earlier than the second.
func dateWindow(fromName, from, toName, to string) (start, end time.Time, err error) {
	if start, err = parseDate(from); err != nil {
		return start, end, invalidRequest(fromName + " must be a date as YYYY-MM-DD")
	}
	if end, err = parseDate(to); err != nil {
		return start, end, invalidRequest(toName + " must be a date as YYYY-MM-DD")
	}
	if !start.IsZero() && !end.IsZero() && !start.Before(end) {
		return start, end, invalidRequest(fromName + " must be earlier than " + toName)
	}
	return start, end, nil
}

func parseDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	return time.ParseInLocation(dateLayout, value, time.UTC)
}

// criteria builds the SEARCH. Only typed values reach it: the validated filters, dates, flags, sender
// addresses, and a UID window.
func (c *Client) criteria(q query) *imap.SearchCriteria {
	filters := q.filters
	criteria := &filters
	criteria.Since, criteria.Before = q.since, q.before
	if q.uidFrom != 0 {
		criteria.UID = []imap.UIDSet{{{Start: imap.UID(q.uidFrom), Stop: imap.UID(q.uidTo)}}}
	}
	senders := c.scope.senders
	if q.sender != "" {
		senders = []string{q.sender}
	}
	if len(senders) > 0 {
		criteria.And(fromAny(senders))
	}
	return criteria
}

// fromAny matches a message from any of the addresses. It only narrows the search; the local check of the
// parsed From address decides.
func fromAny(addresses []string) *imap.SearchCriteria {
	from := func(address string) imap.SearchCriteria {
		return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "From", Value: address}}}
	}
	last := from(addresses[len(addresses)-1])
	for i := len(addresses) - 2; i >= 0; i-- {
		last = imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{from(addresses[i]), last}}}
	}
	return &last
}

// ListMessages opens the folder read-only, searches it with the fixed criteria, and returns the envelopes
// of the newest matches. The caller has already checked the query against the scope.
func (c *Client) ListMessages(ctx context.Context, q query) (*MessagesPage, error) {
	const op = "list messages"
	conn, err := c.connect(ctx, op)
	if err != nil {
		return nil, err
	}
	defer conn.close()

	if err := conn.folderOK(op, q.folder); err != nil {
		return nil, err
	}
	// EXAMINE, never SELECT: the folder is read-only for this session.
	selected, err := conn.client.Select(q.folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, c.service.failure(op, err)
	}
	if q.uidValidity != 0 && selected.UIDValidity != q.uidValidity {
		return nil, invalidRequest("uidvalidity no longer matches this folder; list the folder again without a UID window")
	}
	page := &MessagesPage{Folder: q.folder, UIDValidity: selected.UIDValidity, Messages: []Message{}}

	found, err := conn.client.UIDSearch(c.criteria(q), nil).Wait()
	if err != nil {
		return nil, c.service.failure(op, err)
	}
	uids := found.AllUIDs()
	sort.Slice(uids, func(i, j int) bool { return uids[i] > uids[j] })
	page.Matched = len(uids)
	if len(uids) > q.limit {
		page.HasMore = true
		uids = uids[:q.limit]
	}
	if len(uids) == 0 {
		return page, nil
	}
	if page.Messages, err = c.envelopes(conn, op, uids, q.sender); err != nil {
		return nil, err
	}
	page.Count = len(page.Messages)
	return page, nil
}

// envelopes fetches the envelopes of the UIDs, newest first, without the messages the scope or sender leaves out.
func (c *Client) envelopes(conn *session, op string, uids []imap.UID, sender string) ([]Message, error) {
	messages := []Message{}
	wanted := make(map[imap.UID]bool, len(uids))
	for _, uid := range uids {
		wanted[uid] = true
	}
	buffers, err := conn.client.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{
		UID: true, Envelope: true, Flags: true, RFC822Size: true, InternalDate: true,
	}).Collect()
	if err != nil {
		return nil, c.service.failure(op, err)
	}
	for _, buffer := range buffers {
		// A UID the request did not name, or one seen twice, is a server fault, not a message to return.
		if !wanted[buffer.UID] {
			continue
		}
		delete(wanted, buffer.UID)
		if buffer.Envelope == nil {
			return nil, provider.InvalidResponse(op, c.service.Name+" answered without an envelope")
		}
		if !c.fromAllowed(buffer.Envelope.From) || !fromSender(buffer.Envelope.From, sender) {
			continue
		}
		messages = append(messages,
			messageOf(buffer.UID, buffer.Envelope, buffer.Flags, buffer.RFC822Size, buffer.InternalDate))
	}
	sort.Slice(messages, func(i, j int) bool { return messages[i].UID > messages[j].UID })
	return messages, nil
}

// fromAllowed applies the sender exclusions and allow-list to the parsed From addresses. A message with an
// excluded From address is never allowed. With a list, a message needs at least one From address and every
// one must be on it.
func (c *Client) fromAllowed(from []imap.Address) bool {
	if len(c.scope.senders) == 0 && len(c.scope.exSenders) == 0 {
		return true
	}
	if len(from) == 0 {
		return len(c.scope.senders) == 0
	}
	for i := range from {
		if !c.scope.allowsSender(from[i].Addr()) {
			return false
		}
	}
	return true
}

// fromSender applies the sender argument locally: SEARCH FROM matches substrings, so at least one parsed
// From address must equal it. An empty sender admits every message.
func fromSender(from []imap.Address, sender string) bool {
	if sender == "" {
		return true
	}
	for i := range from {
		if strings.EqualFold(from[i].Addr(), sender) {
			return true
		}
	}
	return false
}

func messageOf(uid imap.UID, envelope *imap.Envelope, flags []imap.Flag, size int64, internalDate time.Time) Message {
	message := Message{
		UID: uint32(uid), From: addressesOf(envelope.From, maxFromAddresses),
		To: addressesOf(envelope.To, maxToAddresses), Subject: clean(envelope.Subject, MaxSubject),
		Flags: []string{}, Size: size,
	}
	if !envelope.Date.IsZero() {
		message.Date = envelope.Date.UTC().Format(time.RFC3339)
	}
	if !internalDate.IsZero() {
		message.InternalDate = internalDate.UTC().Format(time.RFC3339)
	}
	message.Sender, message.SenderTruncated = boundedAddresses(envelope.Sender, MaxEnvelopeAddresses)
	message.ReplyTo, message.ReplyToTruncated = boundedAddresses(envelope.ReplyTo, MaxEnvelopeAddresses)
	message.Cc, message.CcTruncated = boundedAddresses(envelope.Cc, MaxEnvelopeAddresses)
	message.Bcc, message.BccTruncated = boundedAddresses(envelope.Bcc, MaxEnvelopeAddresses)
	message.InReplyTo, message.InReplyToTruncated = messageIDsOf(envelope.InReplyTo, MaxInReplyTo)
	// The client library hands the IDs over without their angle brackets.
	if id := "<" + envelope.MessageID + ">"; validMessageID(id) {
		message.MessageID = id
	}
	for i, flag := range flags {
		if i >= maxFlags {
			break
		}
		message.Flags = append(message.Flags, clean(string(flag), maxFlagText))
	}
	return message
}

// messageIDsOf keeps the well formed message IDs, as <id@host>, up to max. The second result says more well
// formed IDs existed.
func messageIDsOf(ids []string, max int) ([]string, bool) {
	var out []string
	for _, raw := range ids {
		id := "<" + raw + ">"
		if !validMessageID(id) {
			continue
		}
		if len(out) >= max {
			return out, true
		}
		out = append(out, id)
	}
	return out, false
}

func addressesOf(list []imap.Address, max int) []Address {
	out, _ := boundedAddresses(list, max)
	if out == nil {
		out = []Address{}
	}
	return out
}

// boundedAddresses lists the addresses that have an address part, up to max. The second result says more
// existed.
func boundedAddresses(list []imap.Address, max int) ([]Address, bool) {
	var out []Address
	for i := range list {
		address := list[i].Addr()
		if address == "" {
			continue
		}
		if len(out) >= max {
			return out, true
		}
		out = append(out, Address{Name: clean(list[i].Name, maxName), Address: clean(address, maxAddressLength)})
	}
	return out, false
}
