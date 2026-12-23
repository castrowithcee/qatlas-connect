package cli

// boundaryNoTargets are the providers whose connections have no targets, so there is nothing to keep to.
var boundaryNoTargets = map[string]string{
	"google.maps":                 "a key reaches what its project allows",
	"google.measurement-protocol": "the connection is its one data stream",
}

// boundaryExceptions are the tools that change something outside the targets on purpose. The provider's
// documentation says so; a tool that no longer does it leaves the list.
var boundaryExceptions = map[string]string{
	"infomaniak.chat.custom-status.clear": "sets the own user of the token, who is the same in every team",
	"infomaniak.chat.custom-status.set":   "sets the own user of the token, who is the same in every team",
	"infomaniak.chat.profile.update":      "sets the own user of the token, who is the same in every team",
	"infomaniak.chat.status.set":          "sets the own user of the token, who is the same in every team",
	"penpot.teams.create":                 "creates the team a target names later",
	"seatable.base.snapshots.create":      "acts on the one base of the credential, which holds every table",
}

// boundaryUnchecked are the tools the test does not bring to a target check. A tool leaves the list as soon
// as the test does.
var boundaryUnchecked = map[string]string{}
