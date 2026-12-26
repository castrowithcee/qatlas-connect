package manage

import (
	"sort"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// RefusedCertificatesError reports CA certificates the configuration refuses. Its text is the configuration's
// and never holds the certificates.
type RefusedCertificatesError struct{ Err error }

func (e *RefusedCertificatesError) Error() string { return e.Err.Error() }

func (e *RefusedCertificatesError) Unwrap() error { return e.Err }

// ServiceCertsSaved is the outcome of SetServiceCertificates. It never approves anything.
type ServiceCertsSaved struct {
	// Config is the configuration as saved.
	Config *config.Config
	// Warning is the redacted warning of the connection log, "" for none.
	Warning string
	// Check says what is known about the approvals of the service's connections (see ReleaseCheck). It is
	// ReleaseOpen when at least one waits for approval, which Open names; CheckErr is set for
	// ReleaseCheckFailed.
	Check    ReleaseCheck
	CheckErr error
	Open     []string
}

// SetServiceCertificates sets the CA certificates of the existing service name in cfg, loaded at rev, to the
// PEM text pem, or removes them with empty text. It writes the configuration only: the connections of an
// approved service stay open until a person approves them, since the certificates are part of their approval; a
// surface that asked the person approves them with ApproveConsented. Text the configuration refuses is a
// *RefusedCertificatesError; a file that changed since rev is a *config.ConflictError. cfg is not changed.
func (s *Service) SetServiceCertificates(proof AdminProof, cfg *config.Config, rev config.Revision, name,
	pem string) (ServiceCertsSaved, error) {
	var res ServiceCertsSaved
	if err := demandProof(s.vault(), proof); err != nil {
		return res, err
	}
	service, ok := cfg.Services[name]
	if !ok {
		return res, &config.NotThereError{Kind: "service", Name: name}
	}
	service.CACertificates = pem
	cand := cfg.Clone()
	if err := cand.SetService(name, service); err != nil {
		return res, &RefusedCertificatesError{Err: err}
	}
	if err := cand.ValidateChange(); err != nil {
		return res, &RefusedCertificatesError{Err: err}
	}
	logged, err := s.SaveConfig(proof, cfg, cand, rev)
	if err != nil {
		return res, err
	}
	res.Config, res.Warning, res.Check = cand, logged, ReleaseSettled
	var names []string
	for connection, c := range cand.Connections {
		if c.Service == name {
			names = append(names, connection)
		}
	}
	sort.Strings(names)
	for _, connection := range names {
		check, _, err := s.releaseCheck(cand, connection)
		switch check {
		case ReleaseOpen:
			res.Open = append(res.Open, connection)
		case ReleaseSettled:
		default:
			res.Check, res.CheckErr = check, err
			return res, nil
		}
	}
	if len(res.Open) > 0 {
		res.Check = ReleaseOpen
	}
	return res, nil
}
