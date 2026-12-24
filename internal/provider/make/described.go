package makeapi

// The entry members whose text the compact contract of describe prints.
var scenariosListDescribed = []string{
	"id", "name", "team_id", "description", "folder_id", "is_active", "is_paused", "is_invalid", "scheduling",
	"next_exec", "last_edit",
}

var runsListDescribed = []string{
	"id", "status", "type", "timestamp", "duration_ms", "operations", "transfer", "author_name", "detail",
}
