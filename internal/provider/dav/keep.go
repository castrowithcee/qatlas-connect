package dav

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// Named reports which arguments a call names. An update keeps the stored value of every optional member the
// call does not name, so an empty value can remove one.
func Named(raw json.RawMessage) map[string]bool {
	var members map[string]json.RawMessage
	// The arguments were already decoded, so an error cannot happen here.
	_ = json.Unmarshal(raw, &members)
	named := make(map[string]bool, len(members))
	for name := range members {
		named[name] = true
	}
	return named
}

// updateSchemas turns the members of a create schema into those of an update, where an optional member also
// takes the empty value that removes it.
var updateSchemas = strings.NewReplacer(
	`"due":{"type":"string","minLength":10,`, `"due":{"type":"string",`,
	`"end":{"type":"string","minLength":10,`, `"end":{"type":"string",`,
	`"birthday":{"type":"string","minLength":10,`, `"birthday":{"type":"string",`,
	`"start":{"type":"string","minLength":10,"maxLength":40}`, `"start":{"type":"string","maxLength":40}`,
	`"url":{"type":"string","minLength":1,`, `"url":{"type":"string",`,
	`"NEEDS-ACTION","IN-PROCESS","COMPLETED","CANCELLED"]`, `"NEEDS-ACTION","IN-PROCESS","COMPLETED","CANCELLED",""]`,
	`"TENTATIVE","CONFIRMED","CANCELLED"]`, `"TENTATIVE","CONFIRMED","CANCELLED",""]`,
	`"OPAQUE","TRANSPARENT"]`, `"OPAQUE","TRANSPARENT",""]`,
	`"PUBLIC","PRIVATE","CONFIDENTIAL"]`, `"PUBLIC","PRIVATE","CONFIDENTIAL",""]`,
	`"organizer":{"type":"object","properties":{"address":{"type":"string","minLength":3,"maxLength":254},`+
		`"name":{"type":"string","maxLength":256}},"required":["address"],`,
	`"organizer":{"type":"object","properties":{"address":{"type":"string","maxLength":254},`+
		`"name":{"type":"string","maxLength":256}},`,
)

// UpdateSchema returns the update form of create schema members.
func UpdateSchema(members string) string { return updateSchemas.Replace(members) }

// removals is the value that removes an optional member; every member not listed takes "".
var removals = map[string]string{
	"alarms": "[] removes them", "categories": "[] removes them", "nicknames": "[] removes them",
	"attendees": "[] removes them", "emails": "[] removes them", "phones": "[] removes them",
	"addresses": "[] removes them", "urls": "[] removes them", "organizer": "{} removes it",
	"structured_name": "{} removes it", "priority": "0 removes it", "percent": "0 removes it",
	"all_day": "false makes it a timed event", "timezone": `"" means none, for UTC times and all-day events`,
	"end": `"" with all_day means one day`,
}

var createOnlyWords = strings.NewReplacer("; 0 or omitted for none", "", "; omitted for none", "",
	" (default)", "", ", one day after start by default; otherwise required", "")

// UpdateArguments turns the arguments of a create into those of an update: every optional one keeps the
// stored value when omitted, and its description names the value that removes it.
func UpdateArguments(create []capability.Argument) []capability.Argument {
	out := append([]capability.Argument{}, create...)
	for i := range out {
		if out[i].Required {
			continue
		}
		removal := removals[out[i].Name]
		if removal == "" {
			removal = `"" removes it`
		}
		out[i].Description = createOnlyWords.Replace(out[i].Description) + "; omit to keep the stored value, " + removal
	}
	return out
}

// mergeProps returns the stored properties, with those of each named argument taken from the built ones.
func mergeProps(stored, built ical.Props, named map[string]bool, arguments map[string][]string) ical.Props {
	out := ical.Props{}
	for name, props := range stored {
		out[name] = props
	}
	for argument, names := range arguments {
		if !named[argument] {
			continue
		}
		for _, name := range names {
			delete(out, name)
			if props := built[name]; len(props) > 0 {
				out[name] = props
			}
		}
	}
	return out
}

// follows reports whether end is a later moment of the same value type as start.
func follows(start, end *ical.Prop) bool {
	from, startErr := start.DateTime(time.UTC)
	to, endErr := end.DateTime(time.UTC)
	return startErr == nil && endErr == nil && start.ValueType() == end.ValueType() && to.After(from)
}

// zonesFor returns the stored VTIMEZONE definitions that the component refers to.
func zonesFor(stored *ical.Calendar, component *ical.Component) []*ical.Component {
	used := map[string]bool{}
	for _, props := range component.Props {
		for _, prop := range props {
			used[prop.Params.Get(ical.ParamTimezoneID)] = true
		}
	}
	var zones []*ical.Component
	if stored == nil {
		return zones
	}
	for _, child := range stored.Children {
		if id := child.Props.Get(ical.PropTimezoneID); child.Name == ical.CompTimezone && id != nil && used[id.Value] {
			zones = append(zones, child)
		}
	}
	return zones
}

func newCalendar(productID string, children ...*ical.Component) *ical.Calendar {
	calendar := ical.NewCalendar()
	calendar.Props.SetText(ical.PropVersion, "2.0")
	calendar.Props.SetText(ical.PropProductID, productID)
	calendar.Children = children
	return calendar
}

func encodeCalendar(op, noun string, calendar *ical.Calendar) (string, error) {
	var buf bytes.Buffer
	if err := ical.NewEncoder(&buf).Encode(calendar); err != nil || buf.Len() > MaxEventBytes {
		return "", provider.Fail(op, "the "+noun+" could not be encoded within the size limit")
	}
	return buf.String(), nil
}
