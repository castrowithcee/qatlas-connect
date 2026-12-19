package application

import (
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
)

// requestedNames is what an entry says of a tool and a connection that were not resolved: what request asked
// for, or nothing where it is no name, because a caller can write anything there.
func requestedNames(request InvokeRequest) invokelog.Fields {
	var fields invokelog.Fields
	fields.Operation, fields.Version = invokelog.UnresolvedOperation(request.Operation, request.Version)
	// A selector of the form name|id is known by its name.
	name, _, _ := strings.Cut(request.Connection, "|")
	if len(name) <= invokelog.MaxTextLength && config.ValidateName(name) == nil {
		fields.Connection = name
	}
	return fields
}
