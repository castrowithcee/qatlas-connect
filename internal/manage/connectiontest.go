package manage

import (
	"context"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// ConnectionCheck runs the provider's smallest safe authenticated read for a resolved connection. The caller
// supplies it, so this package knows no provider.
type ConnectionCheck func(ctx context.Context, resolved *config.Resolved) (provider.Class, error)

// WithConnectionCheck returns a copy of s that tests connections with check.
func (s *Service) WithConnectionCheck(check ConnectionCheck) *Service {
	c := *s
	c.check = check
	return &c
}

// TestConnection tests a saved connection and logs the test. It needs no proof, as it changes nothing. The
// warning is the redacted failure of the log, which never changes the result. A connection that cannot be
// resolved is not tested, so it leaves no entry.
func (s *Service) TestConnection(ctx context.Context, connection string) (provider.Class, string, error) {
	cfg, err := s.store.Load()
	if err != nil {
		return "", "", err
	}
	resolved, err := cfg.Resolve(connection, "")
	if err != nil {
		return "", "", err
	}
	cfg.ApplyRunningTools(resolved, time.Now())
	class, err := s.check(ctx, resolved)

	result := string(class)
	// A test that ran and failed can explain itself with an error; its result is still the class.
	var failed *provider.TestFailure
	switch {
	case err != nil && !errors.As(err, &failed):
		result = classifyTargetError(err).Code
	case class == provider.ClassOK:
		result = "success"
	}
	var warning string
	recorder := connlog.NewRecorder(s.surface, s.store.Path(), s.vault(), s.processOK)
	if logErr := recorder.RecordConnectionTest(resolved.Name, resolved.ID, result); logErr != nil {
		warning = s.redact("warning: " + logErr.Error())
	}
	return class, warning, err
}
