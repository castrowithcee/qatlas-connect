package accessrequest

import "github.com/castrowithcee/qatlas-connect/internal/invokelog"

var logOperations = map[EventKind]string{
	EventCreate: invokelog.OperationRequestCreate,
	EventExpire: invokelog.OperationRequestExpire,
	EventDrop:   invokelog.OperationRequestDrop,

	EventRemoveCreate: invokelog.OperationRequestRemoveCreate,
	EventRemoveExpire: invokelog.OperationRequestRemoveExpire,
	EventRemoveDrop:   invokelog.OperationRequestRemoveDrop,

	EventCreateConnectionCreate: invokelog.OperationRequestConnectionCreate,
	EventCreateConnectionExpire: invokelog.OperationRequestConnectionExpire,
	EventCreateConnectionDrop:   invokelog.OperationRequestConnectionDrop,
}

// LogOperation is the invocation log operation of an event of this kind, empty for an unknown kind.
func (k EventKind) LogOperation() string { return logOperations[k] }
