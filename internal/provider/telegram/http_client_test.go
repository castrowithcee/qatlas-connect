package telegram

import (
	"net/http"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// newHTTPClient is the client a test hands to the open functions, so it can replace the transport.
func newHTTPClient() *http.Client {
	return provider.NoRedirectClient(defaultTimeout, nil, provider.Trust{})
}
