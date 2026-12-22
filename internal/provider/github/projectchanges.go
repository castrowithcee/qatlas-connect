package github

// ProjectChanges are the settings a project update writes; a nil setting stays unchanged.
type ProjectChanges struct {
	Title            *string `json:"title"`
	ShortDescription *string `json:"short_description"`
	Readme           *string `json:"readme"`
	Public           *bool   `json:"public"`
	Closed           *bool   `json:"closed"`
}

func (p ProjectChanges) check() error {
	if p.Title == nil && p.ShortDescription == nil && p.Readme == nil && p.Public == nil && p.Closed == nil {
		return invalidRequest("name at least one of title, short_description, readme, public, or closed to change")
	}
	if p.Public != nil && *p.Public {
		return invalidRequest("public takes only false; a project becomes public only on GitHub")
	}
	// GitHub ignores an empty short description or readme and answers with success, so an empty value would
	// report a change that never happened.
	if (p.ShortDescription != nil && *p.ShortDescription == "") || (p.Readme != nil && *p.Readme == "") {
		return invalidRequest("short_description and readme need at least 1 character; GitHub ignores an empty " +
			"value and cannot clear either through its API")
	}
	if p.Title != nil {
		return checkProjectTitle(*p.Title)
	}
	return nil
}

func checkProjectTitle(title string) error {
	return (IssueContent{Title: &title}).check(true)
}
