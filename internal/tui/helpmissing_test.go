package tui

import "github.com/castrowithcee/qatlas-kit/helppages"

// helpMissing are the screens that have no help page, each with the reason. A page for an entry, or an entry for
// a screen that is gone, fails TestHelpPagesCoverTheScreens.
func helpMissing() []helppages.MissingPage {
	return nil
}
