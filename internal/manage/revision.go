package manage

import (
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// Revision is the revision the configuration file has now, found without decoding it. A missing file has
// config.RevisionAbsent.
func (s *Service) Revision() (config.Revision, error) {
	_, rev, err := s.store.Snapshot()
	if errors.As(err, new(*config.NotFoundError)) {
		return config.RevisionAbsent, nil
	}
	return rev, err
}
