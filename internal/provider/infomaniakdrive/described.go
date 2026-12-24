package infomaniakdrive

// The entry members whose text the compact contract of describe prints.
var filesListDescribed = []string{
	"id", "name", "type", "mime_type", "size", "parent_id", "status", "created_at", "modified_at",
	"visibility", "path", "sharelink",
}

var linksListDescribed = []string{
	"id", "name", "type", "mime_type", "size", "parent_id", "status", "created_at", "modified_at",
	"visibility", "path", "link",
}

var trashListDescribed = []string{
	"id", "name", "type", "mime_type", "size", "parent_id", "status", "created_at", "modified_at",
	"visibility", "path", "deleted_at", "deleted_by",
}
