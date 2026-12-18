package cli

import (
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-kit/output"
)

// unsupportedStep is the next step of unsupported-capability: the advice the core decided from the reason, or
// else the route to a connection that offers the tool. Without a refused connection no route offers the tool
// at all, and nothing is left to pick.
func unsupportedStep(err error, r route) string {
	var unsupported *capability.UnsupportedError
	if !errors.As(err, &unsupported) || unsupported.Connection == "" {
		return ""
	}
	if step := adviceStep(unsupported.Advice, unsupported.Capability, r); step != "" {
		return step
	}
	if r == routeMCP {
		return "call describe with operation " + unsupported.Capability +
			" and without connection for the connections that offer it, or change the connection in 'qconnect tui'"
	}
	return "'qconnect describe " + unsupported.Capability + "' names the connections that offer it, " +
		"or change the connection in 'qconnect tui'"
}

// selectionStep is the next step of connection-selection, which only the advice of the core can give.
func selectionStep(err error, r route) string {
	var selection *application.ConnectionSelectionError
	if !errors.As(err, &selection) {
		return ""
	}
	return adviceStep(selection.Advice, selection.Operation, r)
}

// adviceStep words the advice of the core for the route. A connection that is off or faulty is the user's to
// switch on or correct, so no request is needed; any other advice is a request on the connection it names.
func adviceStep(advice capability.Advice, tool string, r route) string {
	if advice.Enable != "" {
		do := "switch on connection " + advice.Enable
		if advice.Expired {
			do = "extend active_until of connection " + advice.Enable
		}
		if r == routeCLI {
			return do + " in 'qconnect tui'; no request is needed"
		}
		return "ask the user to " + do + " in 'qconnect tui'; do not request the tool"
	}
	if advice.Correct != "" {
		do := "correct the faulty connection " + advice.Correct
		if r == routeCLI {
			return do + " in 'qconnect tui'; 'qconnect config validate' names the fault"
		}
		return "ask the user to " + do + " in 'qconnect tui'; do not request the tool"
	}
	if advice.Request == "" {
		return ""
	}
	if r == routeMCP {
		return "call invoke with operation qconnect.request and connection " + advice.Request +
			" to ask for the tool " + tool
	}
	return "'qconnect request " + tool + " --connection " + advice.Request + " --reason \"<why>\"' asks for the tool"
}

// unknownOperationStep points an MCP client to search for tool IDs, except where the message already names
// the current ID of a renamed tool.
func unknownOperationStep(err error, r route) string {
	var unknown *application.UnknownOperationError
	if r != routeMCP || (errors.As(err, &unknown) && unknown.RenamedTo != "") {
		return ""
	}
	return "call search to find tool IDs, with all also the tools no connection offers"
}

// stepOfCode is the next step of the codes whose step needs the error itself or the route.
func stepOfCode(err error, r route) string {
	switch codeFor(err) {
	case application.CodeUnsupportedCapability:
		return unsupportedStep(err, r)
	case application.CodeConnectionSelection:
		return selectionStep(err, r)
	case output.CodeTLS:
		return tlsStep(r)
	}
	return unknownOperationStep(err, r)
}

// tlsStep is the next step of a failed secure connection: a certificate is trusted by a person only, since the
// service's certificates are part of the approval of its connections.
func tlsStep(r route) string {
	if r == routeMCP || r == routeAgent {
		return "an agent cannot trust a certificate; ask the user to test the connection in 'qconnect tui', which " +
			"checks the certificate and asks whether it is their own device, or to check the server certificate and URL"
	}
	return "test the connection in 'qconnect tui', which checks the certificate and asks whether it is your own " +
		"device, or check the server certificate and URL; with a certificate file, use " +
		"'qconnect config certificates set <service> <file>' and approve the connections of the service"
}
