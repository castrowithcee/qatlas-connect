package manage

import (
	"fmt"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// TemporaryEdit is what a person sets for one temporary tool of a connection: Tool, spelled like an entry of a
// tools list, is offered for Span from now, whether or not it has an entry already. A Span of zero ends its entry.
type TemporaryEdit struct {
	Tool string
	Span time.Duration
}

// EditTemporaryTools applies edits in order to the connection name of cfg at now, the one way any surface offers,
// extends, or ends a temporary tool. A tool keeps at most one entry. On an error cfg is as it was. It approves
// nothing: whoever saves cfg approves by a policy that knows what was open before.
func EditTemporaryTools(cfg *config.Config, name string, now time.Time, edits ...TemporaryEdit) error {
	was, ok := cfg.Connections[name]
	if !ok {
		return &config.NotThereError{Kind: "connection", Name: name}
	}
	metadata := providerOf(cfg, name)
	for _, edit := range edits {
		if err := editTemporaryTool(cfg, metadata, name, now, edit); err != nil {
			cfg.Connections[name] = was
			return err
		}
	}
	return nil
}

// providerOf is the metadata of the provider the connection name of cfg reaches.
func providerOf(cfg *config.Config, name string) config.ProviderMetadata {
	metadata, _ := cfg.ProviderMetadata(cfg.Services[cfg.Connections[name].Service].Provider)
	return metadata
}

func editTemporaryTool(cfg *config.Config, metadata config.ProviderMetadata, name string, now time.Time,
	edit TemporaryEdit) error {
	conn := cfg.Connections[name]
	rest := slices.DeleteFunc(slices.Clone(conn.TemporaryTools),
		func(entry config.TemporaryTool) bool { return entry.Tool == edit.Tool })
	releasing := runningEntriesOf(metadata, conn, edit.Tool, now)
	running := slices.ContainsFunc(releasing, func(entry config.TemporaryTool) bool { return entry.Tool == edit.Tool })
	if !running && len(releasing) > 0 {
		return fmt.Errorf("%s is offered by the temporary entry %s; change that entry instead", edit.Tool, releasing[0].Tool)
	}
	if edit.Span <= 0 {
		if len(rest) == len(conn.TemporaryTools) {
			return fmt.Errorf("connection %s has no temporary tool %s", name, edit.Tool)
		}
		conn.TemporaryTools = rest
		cfg.Connections[name] = conn
		return nil
	}
	conn.TemporaryTools = append(rest, config.TemporaryTool{Tool: edit.Tool, Until: LimitEnd(now, edit.Span)})
	cfg.Connections[name] = conn
	return temporaryRefusal(cfg, metadata, name, edit.Tool, now)
}

// temporaryRefusal is why the running temporary entry of the connection name of cfg cannot be: it names no tool, or
// offers none beyond the connection's lasting selection. A connection that is switched off is no reason, since
// it offers the tool as soon as it is on.
func temporaryRefusal(cfg *config.Config, metadata config.ProviderMetadata, name, entry string, now time.Time) error {
	conn := cfg.Connections[name]
	named := 0
	var refusal config.Refusal
	for _, tool := range metadata.Tools {
		if !config.ToolListCovers(metadata.ID, []string{entry}, tool) {
			continue
		}
		named++
		if refused := cfg.ConnectionRefusal(name, tool, now); refused != "" && refused != config.RefusalDisabled {
			refusal = refused
		} else if !config.SelectionOffers(metadata, conn.Tools, conn.Effects, tool) {
			return nil
		}
	}
	switch {
	case named == 0:
		return fmt.Errorf("%q names no tool of this connection's provider", entry)
	case refusal == "":
		return fmt.Errorf("%s is offered without an end already; take it out of the connection's selection first to limit it", entry)
	case refusal == config.RefusalOutsideTargets:
		return fmt.Errorf("the targets of the connection do not reach %s", entry)
	case refusal == config.RefusalNoLocalFiles:
		return fmt.Errorf("the connection releases no directory for the local files of %s", entry)
	}
	return fmt.Errorf("connection %s offers no tool until it is corrected: %s", name, refusal)
}

// TemporaryEntriesOf returns the temporary entries of the connection name that offer tool at now, its own entry
// before the prefixes that cover it: what a surface names beside the tool, and the Tool of the TemporaryEdit that
// extends or ends it. tool may be a prefix, which only its own entry offers.
func TemporaryEntriesOf(cfg *config.Config, name, tool string, now time.Time) []config.TemporaryTool {
	return runningEntriesOf(providerOf(cfg, name), cfg.Connections[name], tool, now)
}

func runningEntriesOf(metadata config.ProviderMetadata, conn config.Connection, tool string, now time.Time) []config.TemporaryTool {
	var own, prefixes []config.TemporaryTool
	for _, entry := range conn.TemporaryTools {
		switch {
		case !entry.Running(now):
		case entry.Tool == tool:
			own = append(own, entry)
		case slices.ContainsFunc(metadata.Tools, func(t config.ToolMetadata) bool {
			return t.ID == tool && config.ToolListCovers(metadata.ID, []string{entry.Tool}, t)
		}):
			prefixes = append(prefixes, entry)
		}
	}
	return append(own, prefixes...)
}

// TemporaryChoices returns the tools a person can newly offer for a limited time on the connection name at now, in
// catalog order: those it does not offer and EditTemporaryTools would accept.
func TemporaryChoices(cfg *config.Config, name string, now time.Time) []config.ToolMetadata {
	conn, metadata, probe := cfg.Connections[name], providerOf(cfg, name), cfg.Clone()
	var out []config.ToolMetadata
	for _, tool := range metadata.Tools {
		if len(runningEntriesOf(metadata, conn, tool.ID, now)) > 0 {
			continue
		}
		probe.Connections[name] = conn
		if editTemporaryTool(probe, metadata, name, now, TemporaryEdit{Tool: tool.ID, Span: time.Minute}) == nil {
			out = append(out, tool)
		}
	}
	return out
}

// TemporarySaved is the outcome of SaveTemporaryTools.
type TemporarySaved struct {
	// Config is the configuration as saved.
	Config *config.Config
	// Warning is the redacted warning of the connection log, "" for none.
	Warning string
	// Approval is what became of the connection's approval. It stays open when it was open before, so an entry
	// that came into the file another way is never released along with the person's own.
	Approval ApprovalResult
}

// SaveTemporaryTools applies edits to the connection name in cfg, loaded at rev, saves, and approves the
// connection for exactly this change. Nothing is written without the proof an encrypted vault demands. A file that
// changed since rev is a *config.ConflictError. cfg is not changed.
func (s *Service) SaveTemporaryTools(proof AdminProof, cfg *config.Config, rev config.Revision, name string,
	edits ...TemporaryEdit) (TemporarySaved, error) {
	var res TemporarySaved
	if err := demandProof(s.vault(), proof); err != nil {
		return res, err
	}
	cand := cfg.Clone()
	if err := EditTemporaryTools(cand, name, s.requestNow(), edits...); err != nil {
		return res, err
	}
	if err := cand.ValidateChange(); err != nil {
		return res, err
	}
	before := SnapshotApprovals(s.vault(), cfg)
	warning, err := s.SaveConfig(proof, cfg, cand, rev)
	if err != nil {
		return res, err
	}
	res.Config, res.Warning = cand, warning
	res.Approval = ApproveAfterChange(proof, s.vault(), before, cand, name, ApprovalDirectNewlyOpened)
	return res, nil
}
