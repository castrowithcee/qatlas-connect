package bookstack

import "github.com/castrowithcee/qatlas-connect/internal/provider"

// maxScanRequests bounds how many list requests one listing may send, so a server that ignores the filter
// or reports an endless total cannot keep the call reading.
const maxScanRequests = 200

// scanLimitError refuses a listing that needs more than maxScanRequests. An unfiltered one can be read in
// parts; a filtered one starts from the first row on every call, so only a narrower filter helps.
func scanLimitError(op string, filtered bool, narrow string) error {
	message := "the listing exceeds the scan limit"
	if !filtered {
		message += "; read it in parts with limit and offset"
	} else if narrow != "" {
		message += "; narrow it with " + narrow
	}
	return &provider.Error{Class: provider.ClassInvalidResponse, Op: op, Message: message}
}
