package googlemeasurementprotocol

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// scalar reports whether raw is a JSON string, number, or boolean, and the length of a string in characters.
func scalar(raw json.RawMessage) (isString bool, length int, ok bool) {
	if len(raw) == 0 {
		return false, 0, false
	}
	switch raw[0] {
	case '"':
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return false, 0, false
		}
		return true, utf8.RuneCountInString(s), true
	case 't', 'f':
		return false, 0, true
	case 'n', '{', '[':
		return false, 0, false
	}
	return false, 0, true
}

// checkName applies the rules shared by event, parameter, and user property names.
func checkName(kind, name string, limit int) error {
	switch {
	case len(name) > limit:
		return badRequest(kind + " names must be at most " + strconv.Itoa(limit) + " characters")
	case !namePattern.MatchString(name):
		return badRequest(kind + " names must use only letters, digits, and underscores and start with a letter")
	}
	return nil
}

func reservedPrefix(name string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func validIdentifier(value string) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= maxIdentifierLength
}

// checkTimestamp accepts an absent time or one within the past 72 hours.
func checkTimestamp(field string, micros *int64) error {
	if micros == nil {
		return nil
	}
	current := now().UnixMicro()
	if *micros > current || *micros < current-maxPastMicros {
		return badRequest(field + " must be a time in microseconds within the past 72 hours")
	}
	return nil
}

func checkRequest(a *sendArguments) error {
	if strings.TrimSpace(a.ClientID) == "" || !validIdentifier(a.ClientID) {
		return badRequest("client_id is required: a non-empty UTF-8 text of at most " + strconv.Itoa(maxIdentifierLength) + " characters")
	}
	if a.UserID != "" && !validIdentifier(a.UserID) {
		return badRequest("user_id must be UTF-8 text of at most " + strconv.Itoa(maxIdentifierLength) + " characters")
	}
	if len(a.Events) == 0 {
		return badRequest("events needs at least one event")
	}
	if len(a.Events) > maxEvents {
		return badRequest("events holds at most " + strconv.Itoa(maxEvents) + " events per request")
	}
	if err := checkTimestamp("timestamp_micros", a.TimestampMicros); err != nil {
		return err
	}
	return checkConsent(a.Consent)
}

func checkConsent(consent map[string]string) error {
	for key, value := range consent {
		if (key != "ad_user_data" && key != "ad_personalization") || (value != "GRANTED" && value != "DENIED") {
			return badRequest("consent takes ad_user_data and ad_personalization, each GRANTED or DENIED")
		}
	}
	return nil
}

func buildUserProperties(given map[string]json.RawMessage) (map[string]map[string]json.RawMessage, error) {
	if len(given) > maxUserProps {
		return nil, badRequest("user_properties holds at most " + strconv.Itoa(maxUserProps) + " entries")
	}
	properties := make(map[string]map[string]json.RawMessage, len(given))
	for name, raw := range given {
		if err := checkName("user property", name, maxPropNameLen); err != nil {
			return nil, err
		}
		if reservedUserProps[name] || reservedPrefix(name, "firebase_", "ga_", "google_") {
			return nil, badRequest("a user property name is reserved by Google")
		}
		isString, length, ok := scalar(raw)
		if !ok {
			return nil, badRequest("a user property value must be a string, number, or boolean")
		}
		if isString && length > maxPropValueLen {
			return nil, badRequest("a user property value must be at most " + strconv.Itoa(maxPropValueLen) + " characters")
		}
		properties[name] = map[string]json.RawMessage{"value": raw}
	}
	return properties, nil
}

func checkParam(name string, raw json.RawMessage) error {
	if err := checkName("parameter", name, maxNameLength); err != nil {
		return err
	}
	if name == "firebase_conversion" || reservedPrefix(name, "firebase_", "ga_", "google_") {
		return badRequest("a parameter name is reserved by Google")
	}
	isString, length, ok := scalar(raw)
	if !ok {
		return badRequest("a parameter value must be a string, number, or boolean")
	}
	if isString && length > maxParamValue {
		return badRequest("a parameter value must be at most " + strconv.Itoa(maxParamValue) + " characters")
	}
	return nil
}

func buildEvent(e eventArgument) (map[string]any, error) {
	if err := checkName("event", e.Name, maxNameLength); err != nil {
		return nil, err
	}
	if reservedEvents[e.Name] {
		return nil, badRequest("an event name is reserved by Google or allowed only for app streams")
	}
	if len(e.Params) > maxParams {
		return nil, badRequest("an event holds at most " + strconv.Itoa(maxParams) + " parameters")
	}
	for name, raw := range e.Params {
		if err := checkParam(name, raw); err != nil {
			return nil, err
		}
	}
	if err := checkTimestamp("an event's timestamp_micros", e.TimestampMicros); err != nil {
		return nil, err
	}
	event := map[string]any{"name": e.Name}
	if len(e.Params) > 0 {
		event["params"] = e.Params
	}
	if e.TimestampMicros != nil {
		event["timestamp_micros"] = *e.TimestampMicros
	}
	return event, nil
}

func buildBody(a *sendArguments) ([]byte, error) {
	if err := checkRequest(a); err != nil {
		return nil, err
	}
	properties, err := buildUserProperties(a.UserProperties)
	if err != nil {
		return nil, err
	}
	events := make([]map[string]any, 0, len(a.Events))
	for _, e := range a.Events {
		event, err := buildEvent(e)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	body := map[string]any{"client_id": a.ClientID, "events": events}
	if a.UserID != "" {
		body["user_id"] = a.UserID
	}
	if a.TimestampMicros != nil {
		body["timestamp_micros"] = *a.TimestampMicros
	}
	if a.NonPersonalized != nil {
		body["non_personalized_ads"] = *a.NonPersonalized
	}
	if len(a.Consent) > 0 {
		body["consent"] = a.Consent
	}
	if len(properties) > 0 {
		body["user_properties"] = properties
	}
	if err := a.requestDetails.addTo(body); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, badRequest("the arguments could not be encoded")
	}
	if len(payload) >= maxBodyBytes {
		return nil, badRequest("the request body must stay under 130 kB; send fewer or smaller events")
	}
	return payload, nil
}
