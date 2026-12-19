package application

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Bounds of a search query. Every term is compared with every tool, so an unbounded query would keep the
// process busy past any time limit.
const (
	maxQueryRunes = 1000
	maxQueryTerms = 20
)

// checkedSearch refuses a query over the bounds and replaces the connection filter by the name it selects.
// A connection that selects nothing stays as it is, so the catalog reports it; only an ambiguous one fails here.
func (c *Core) checkedSearch(request SearchRequest) (SearchRequest, error) {
	if utf8.RuneCountInString(request.Query) > maxQueryRunes || len(strings.Fields(request.Query)) > maxQueryTerms {
		return request, &InvalidRequestError{Message: fmt.Sprintf("query is too long: at most %d terms and %d characters",
			maxQueryTerms, maxQueryRunes)}
	}
	if request.Connection == "" {
		return request, nil
	}
	name, err := c.connectionName(request.Connection)
	var ambiguous *ConnectionAmbiguousError
	if errors.As(err, &ambiguous) {
		return request, err
	}
	if err == nil {
		request.Connection = name
	}
	return request, nil
}
