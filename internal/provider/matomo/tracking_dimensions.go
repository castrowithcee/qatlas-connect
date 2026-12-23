package matomo

import (
	"net/url"
	"sort"
	"unicode/utf8"
)

// trackingDimensions validates the custom dimension values and stores them.
func trackingDimensions(form url.Values, dimensions map[string]string) error {
	if len(dimensions) > maxDimensions {
		return invalidArgument("dimensions holds at most 20 values")
	}
	ids := make([]string, 0, len(dimensions))
	for id := range dimensions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		value := dimensions[id]
		if !dimensionPattern.MatchString(id) || !formText(value) || utf8.RuneCountInString(value) > maxTrackingShort {
			return invalidArgument("a dimension needs a numeric ID and a text of at most 255 characters")
		}
		form.Set("dimension"+id, value)
	}
	return nil
}
