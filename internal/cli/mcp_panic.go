package cli

import (
	"github.com/castrowithcee/qatlas-connect/internal/application"
)

// runToolCall returns what run returns. A panic in it ends this call alone: the client gets an error, and the
// entry the core may have logged as a success before the panic carries that error too.
func (s *mcpServer) runToolCall(call *mcpCall, run func() (map[string]any, error)) (result map[string]any, err error) {
	defer func() {
		if recover() == nil {
			return
		}
		descriptor, _, _ := s.registry.Lookup(call.operation)
		err = application.NewPanicError(descriptor)
		result = toolResult(nil, err, s.opts.Redactor)
		if call.core != nil {
			call.core.Result = string(codeFor(err))
		}
	}()
	return run()
}

// finishToolCall writes the response, unless the call was cancelled, and then its log entry.
func (s *mcpServer) finishToolCall(ex *mcpExchange, call *mcpCall, key string, pending *mcpPending,
	response mcpResponse, err error) {
	defer func() {
		if recover() != nil {
			s.writeAudit([]byte("qconnect: warning: could not write the response or the invocation log of a call"))
		}
	}()
	n, written := s.answerToolCall(key, pending, response)
	s.logToolCall(ex, call, err, n, written)
}

func (s *mcpServer) answerToolCall(key string, pending *mcpPending, response mcpResponse) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer delete(s.pending, key)
	if pending.cancelled {
		return 0, false
	}
	return s.writeResponse(response)
}

// loadCore and logWriter hold the lock that guards the resolver of the server only while they build, and also
// release it when that panics.
func (s *mcpServer) loadCore(withSecrets bool) (*application.Core, string, error) {
	s.coreMu.Lock()
	defer s.coreMu.Unlock()
	core, _, configPath, err := loadCore(s.opts, s.registry, withSecrets)
	return core, configPath, err
}

func (s *mcpServer) logWriter(dir string) invokeLogWriter {
	s.coreMu.Lock()
	defer s.coreMu.Unlock()
	return newInvokeLogWriter(s.opts, dir)
}
