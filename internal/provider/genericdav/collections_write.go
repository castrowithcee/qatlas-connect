package genericdav

import (
	"encoding/json"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

const (
	nameArgSchema        = `"name":{"type":"string","minLength":1,"maxLength":256}`
	currentNameArgSchema = `"name":{"type":"string","maxLength":256}`
	descriptionArgSchema = `"description":{"type":"string","maxLength":1024}`
	colorArgSchema       = `"color":{"type":"string","pattern":"^#[0-9A-Fa-f]{6}([0-9A-Fa-f]{2})?$"}`
)

// CollectionWriteResult is the result of the calendar and address book create, update, and delete tools.
type CollectionWriteResult = dav.CollectionWriteResult

// collectionWrite describes what differs between the calendar and the address book tools.
type collectionWrite struct {
	object, argument, noun, entries, example string
}

var (
	calendarWrite = collectionWrite{"calendars", "calendar", "calendar", "events and tasks", "work"}
	bookWrite     = collectionWrite{"address-books", "addressbook", "address book", "contacts", "main"}
)

func (w collectionWrite) descriptor(verb string, effect capability.Effect, idempotency capability.Idempotency,
	title, description string, input string, required []string, arguments []capability.Argument,
	example string) capability.Descriptor {
	flag := map[string]string{"create": "created", "update": "updated", "delete": "deleted"}[verb]
	list, _ := json.Marshal(required)
	return capability.Descriptor{
		ID: Provider + "." + w.object + "." + verb, Version: 1, Title: title, Description: description,
		Tags: []string{"dav", w.argument, verb}, Provider: Provider,
		RequiresToolAllowList: verb == "delete",
		Risk: capability.Risk{Effect: effect, Idempotency: idempotency,
			Confirmation: capability.ConfirmationRequired, OpenWorld: true, DataSensitivity: collectionsSensitivity},
		InputSchema: json.RawMessage(`{"type":"object","properties":{"` + w.argument +
			`":{"type":"string","minLength":1,"maxLength":128},` + input + `},"required":` + string(list) +
			`,"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{"` + w.argument + `":{"type":"string"},` +
			strconv.Quote(flag) + `:{"type":"boolean"}},"required":["` + w.argument + `","` + flag +
			`"],"additionalProperties":false}`),
		Arguments: append([]capability.Argument{{Name: w.argument, Required: true,
			Description: "ID that the connection's " + w.argument + "/ID target names"}}, arguments...),
		Fields: []capability.Field{
			{Name: w.argument, Description: "ID of the " + w.noun},
			{Name: flag, Description: "True when the server accepted the change"},
		},
		Examples: []capability.Example{{Description: title, Arguments: json.RawMessage(example)}},
	}
}

func (w collectionWrite) create(input string, arguments []capability.Argument, example string) capability.Descriptor {
	return w.descriptor("create", capability.EffectCreate, capability.IdempotencyNonIdempotent,
		"Create "+article(w.noun),
		"Create the "+w.noun+" that the connection already names as target "+w.argument+"/ID and that does "+
			"not exist yet: a person adds the target first, then this tool creates it under that ID; no tool "+
			"changes targets. One listing of the home set, then one request; an existing collection is never "+
			"changed. A server may not offer this. The request is never repeated after an unclear result",
		nameArgSchema+`,`+input, []string{w.argument, "name"},
		append([]capability.Argument{{Name: "name", Required: true, Description: "Display name, at most 256 bytes"}},
			arguments...), example)
}

func (w collectionWrite) update(input string, arguments []capability.Argument, example string) capability.Descriptor {
	return w.descriptor("update", capability.EffectUpdate, capability.IdempotencyIdempotent,
		"Change "+article(w.noun),
		"Change the display name or other properties of one allow-listed "+w.noun+"; omitted values stay. One "+
			"listing of the home set proves that it is "+article(w.noun)+", then one PROPPATCH; a partly refused "+
			"change is reported. The request is never repeated after an unclear result",
		nameArgSchema+`,`+input, []string{w.argument},
		append([]capability.Argument{{Name: "name", Description: "New display name, at most 256 bytes"}},
			arguments...), example)
}

func (w collectionWrite) delete(extra string) capability.Descriptor {
	return w.descriptor("delete", capability.EffectDelete, capability.IdempotencyIdempotent,
		"Delete "+article(w.noun),
		"Delete one allow-listed "+w.noun+" for good, with ALL "+w.entries+" in it; CalDAV and CardDAV report "+
			"no number of entries. name must be its current display name as "+w.object+".list reports it, empty "+
			"if it has none; a different name deletes nothing"+extra+". One listing of the home set, then one "+
			"DELETE, never repeated after an unclear result",
		currentNameArgSchema, []string{w.argument, "name"},
		[]capability.Argument{{Name: "name", Required: true,
			Description: "Current display name of the " + w.noun + ", empty if it has none"}},
		`{"`+w.argument+`":"`+w.example+`","name":"Old"}`)
}

func article(noun string) string {
	if noun == "address book" {
		return "an " + noun
	}
	return "a " + noun
}

var (
	descriptionArgument = capability.Argument{Name: "description", Description: "Description, at most 1024 bytes"}
	newDescription      = capability.Argument{Name: "description",
		Description: "New description, at most 1024 bytes; empty removes it"}
	colorArgument = capability.Argument{Name: "color", Description: "Color as #RRGGBB or #RRGGBBAA"}
)

var (
	calendarsCreate = calendarWrite.create(descriptionArgSchema+`,`+colorArgSchema,
		[]capability.Argument{descriptionArgument, colorArgument},
		`{"calendar":"work","name":"Work","color":"#3366CC"}`)
	calendarsUpdate = calendarWrite.update(descriptionArgSchema+`,`+colorArgSchema,
		[]capability.Argument{newDescription, colorArgument},
		`{"calendar":"work","name":"Work 2027"}`)
	calendarsDelete = calendarWrite.delete("; the server's default calendar is refused")

	addressbooksCreate = bookWrite.create(descriptionArgSchema, []capability.Argument{descriptionArgument},
		`{"addressbook":"main","name":"Clients"}`)
	addressbooksUpdate = bookWrite.update(descriptionArgSchema, []capability.Argument{newDescription},
		`{"addressbook":"main","description":"Current clients"}`)
	addressbooksDelete = bookWrite.delete("")
)

// deleteSummary says what a confirmed delete would remove, from the arguments alone.
func deleteSummary(w collectionWrite) capability.SummaryFunc {
	return func(raw json.RawMessage) string {
		var a struct{ Calendar, Addressbook, Name string }
		if json.Unmarshal(raw, &a) != nil {
			return ""
		}
		name := "without a display name"
		if a.Name != "" {
			name = "with the display name " + strconv.Quote(a.Name)
		}
		return "Delete the " + w.noun + " " + strconv.Quote(a.Calendar+a.Addressbook) + " " + name +
			" and ALL " + w.entries + " in it, for good"
	}
}
