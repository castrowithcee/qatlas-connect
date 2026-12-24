package dav

// DescribedEventFields names the members of a listed event whose text the compact contract of describe
// prints.
var DescribedEventFields = []string{
	"id", "uid", "summary", "description", "location", "start", "end", "all_day", "timezone", "status",
	"rrule", "organizer", "attendees", "etag", "recurrence_id",
}
