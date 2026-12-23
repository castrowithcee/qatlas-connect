package googlecloud

import (
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// objectHoldsArguments are the holds objects.insert, objects.copy, and objects.compose can set on the object
// they create, under the names of objects.patch. A hold that is not named is not sent, so the default of the
// bucket applies; false is sent as false.
type objectHoldsArguments struct {
	TemporaryHold  *bool `json:"temporary_hold"`
	EventBasedHold *bool `json:"event_based_hold"`
}

const objectHoldProps = `"temporary_hold":{"type":"boolean"},"event_based_hold":{"type":"boolean"}`

var (
	writeTemporaryHoldArgument = capability.Argument{Name: "temporary_hold", Description: "True to create the " +
		"object under a temporary hold, which protects it from deletion and replacement until objects.patch " +
		"releases it"}
	writeEventBasedHoldArgument = capability.Argument{Name: "event_based_hold", Description: "True to create the " +
		"object under an event-based hold, which protects it from deletion and replacement until objects.patch " +
		"releases it; false overrides a bucket's default event-based hold"}
)

func (h objectHoldsArguments) named() bool { return h.TemporaryHold != nil || h.EventBasedHold != nil }

func (h objectHoldsArguments) apply(object map[string]any) {
	if h.TemporaryHold != nil {
		object["temporaryHold"] = *h.TemporaryHold
	}
	if h.EventBasedHold != nil {
		object["eventBasedHold"] = *h.EventBasedHold
	}
}

// note is the part of a confirmation that names the holds.
func (h objectHoldsArguments) note() string {
	out := ""
	if h.TemporaryHold != nil {
		out += "; temporary_hold=" + strconv.FormatBool(*h.TemporaryHold)
	}
	if h.EventBasedHold != nil {
		out += "; event_based_hold=" + strconv.FormatBool(*h.EventBasedHold)
	}
	return out
}
