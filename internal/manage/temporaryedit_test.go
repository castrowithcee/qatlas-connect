package manage

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

func offerFor(tool string, span time.Duration) TemporaryEdit {
	return TemporaryEdit{Tool: tool, Span: span}
}

func TestEditTemporaryToolsKeepsOneEntryPerTool(t *testing.T) {
	const tool = "wiki.pages.delete"
	past, soon, later := decisionEpoch.Add(-time.Hour), decisionEpoch.Add(time.Minute), decisionEpoch.Add(time.Hour)
	other := temporaryAt("wiki.pages.update", later)
	prefix := temporaryAt("wiki.pages.*", soon)
	for name, tc := range map[string]struct {
		entries []config.TemporaryTool
		edit    TemporaryEdit
		want    []config.TemporaryTool
		refused string
	}{
		"new":             {nil, offerFor(tool, time.Hour), []config.TemporaryTool{temporaryAt(tool, later)}, ""},
		"own allow-list":  {nil, offerFor("wiki.admin.reset", time.Hour), []config.TemporaryTool{temporaryAt("wiki.admin.reset", later)}, ""},
		"prefix":          {nil, offerFor("wiki.pages.*", time.Hour), []config.TemporaryTool{temporaryAt("wiki.pages.*", later)}, ""},
		"extended":        {[]config.TemporaryTool{temporaryAt(tool, soon), other}, offerFor(tool, time.Hour), []config.TemporaryTool{other, temporaryAt(tool, later)}, ""},
		"expired":         {[]config.TemporaryTool{temporaryAt(tool, past)}, offerFor(tool, time.Hour), []config.TemporaryTool{temporaryAt(tool, later)}, ""},
		"unreadable":      {[]config.TemporaryTool{{Tool: tool, Until: "soon"}}, offerFor(tool, time.Hour), []config.TemporaryTool{temporaryAt(tool, later)}, ""},
		"listed twice":    {[]config.TemporaryTool{temporaryAt(tool, soon), temporaryAt(tool, later)}, offerFor(tool, time.Hour), []config.TemporaryTool{temporaryAt(tool, later)}, ""},
		"ended":           {[]config.TemporaryTool{temporaryAt(tool, soon), other}, TemporaryEdit{Tool: tool}, []config.TemporaryTool{other}, ""},
		"prefix ended":    {[]config.TemporaryTool{prefix, other}, TemporaryEdit{Tool: prefix.Tool}, []config.TemporaryTool{other}, ""},
		"beside a prefix": {[]config.TemporaryTool{prefix, temporaryAt(tool, later)}, TemporaryEdit{Tool: tool}, []config.TemporaryTool{prefix}, ""},

		"covered by a prefix":       {[]config.TemporaryTool{prefix}, offerFor(tool, time.Hour), nil, "temporary entry wiki.pages.*"},
		"ended by its prefix alone": {[]config.TemporaryTool{prefix}, TemporaryEdit{Tool: tool}, nil, "temporary entry wiki.pages.*"},
		"nothing to end":            {nil, TemporaryEdit{Tool: tool}, nil, "no temporary tool"},
		"offered for good":          {nil, offerFor("wiki.pages.get", time.Hour), nil, "without an end already"},
		"unknown":                   {nil, offerFor("wiki.pages.absent", time.Hour), nil, "names no tool"},
		"allow-list by prefix":      {nil, offerFor("wiki.admin.*", time.Hour), nil, "names no tool"},
	} {
		for mode, conn := range map[string]config.Connection{
			"effects": {Service: "svc", Effects: []config.Effect{config.EffectRead}},
			"tools":   {Service: "svc", Tools: []string{"wiki.pages.get", "wiki.pages.list"}},
		} {
			cfg := config.New(decisionCatalog{})
			cfg.Services["svc"] = config.Service{Provider: "wiki"}
			conn.TemporaryTools = tc.entries
			cfg.Connections["c"] = conn
			err := EditTemporaryTools(cfg, "c", decisionEpoch, tc.edit)
			got := cfg.Connections["c"].TemporaryTools
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) || !slices.Equal(got, tc.entries) {
					t.Errorf("%s, %s: %v, %v, want refused for %q", name, mode, got, err, tc.refused)
				}
				continue
			}
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("%s, %s: %v, %v, want %v", name, mode, got, err, tc.want)
			}
		}
	}
}

func TestTemporaryEntriesNameWhatOffersATool(t *testing.T) {
	cfg := config.New(decisionCatalog{})
	cfg.Services["svc"] = config.Service{Provider: "wiki"}
	cfg.Connections["c"] = config.Connection{Service: "svc", Tools: []string{}, Disabled: true,
		TemporaryTools: []config.TemporaryTool{temporaryAt("wiki.pages.*", decisionEpoch.Add(time.Hour)),
			temporaryAt("wiki.pages.get", decisionEpoch.Add(time.Minute)), temporaryAt("wiki.spaces.get", decisionEpoch)}}
	for tool, want := range map[string][]string{
		"wiki.pages.get": {"wiki.pages.get", "wiki.pages.*"}, "wiki.pages.list": {"wiki.pages.*"}, "wiki.pages.*": {"wiki.pages.*"},
		"wiki.spaces.get": nil, "wiki.admin.reset": nil,
	} {
		var got []string
		for _, entry := range TemporaryEntriesOf(cfg, "c", tool, decisionEpoch) {
			got = append(got, entry.Tool)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s is offered by %v, want %v", tool, got, want)
		}
	}
	var choices []string
	for _, tool := range TemporaryChoices(cfg, "c", decisionEpoch) {
		choices = append(choices, tool.ID)
	}
	if want := []string{"wiki.admin.reset", "wiki.pages.purge", "wiki.spaces.create", "wiki.spaces.get"}; !slices.Equal(choices, want) {
		t.Errorf("choices = %v, want %v", choices, want)
	}
}

type boundedCatalog struct{ metadata config.ProviderMetadata }

func (c boundedCatalog) ProviderMetadata(id string) (config.ProviderMetadata, bool) {
	return c.metadata, id == c.metadata.ID
}
func (c boundedCatalog) ProviderMetadataAll() []config.ProviderMetadata {
	return []config.ProviderMetadata{c.metadata}
}

// A tool that the targets or the released directories keep out would stay refused, so it is not offered at all.
func TestATemporaryToolStaysWithinTheBoundsOfTheConnection(t *testing.T) {
	cfg := config.New(boundedCatalog{config.ProviderMetadata{ID: "box",
		Target: config.TargetMetadata{Reaches: func(tool string, targets []string) (bool, []string) {
			return tool != "box.rooms.drop" || len(targets) > 0, nil
		}},
		Tools: []config.ToolMetadata{
			{ID: "box.rooms.drop", Effect: config.EffectDelete},
			{ID: "box.rooms.save", Effect: config.EffectDelete, LocalFiles: config.LocalFilesWrite},
		}}})
	cfg.Services["svc"] = config.Service{Provider: "box"}
	cfg.Connections["c"] = config.Connection{Service: "svc"}
	for tool, want := range map[string]string{"box.rooms.drop": "targets", "box.rooms.save": "directory"} {
		if err := EditTemporaryTools(cfg, "c", decisionEpoch, offerFor(tool, time.Hour)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want a refusal for its %s", tool, err, want)
		}
	}
	if got := TemporaryChoices(cfg, "c", decisionEpoch); got != nil {
		t.Errorf("choices = %v, want none", got)
	}
}

// saveTemporary loads the file as it is and saves edits to "vaulted".
func (w *decisionWorld) saveTemporary(edits ...TemporaryEdit) TemporarySaved {
	w.t.Helper()
	cfg, rev, err := w.svc.Load()
	if err != nil {
		w.t.Fatal(err)
	}
	saved, err := w.svc.SaveTemporaryTools(w.proof, cfg, rev, "vaulted", edits...)
	if err != nil {
		w.t.Fatal(err)
	}
	return saved
}

// Offering, extending, and ending are each approved with the save, logged once, and leave the selection as it is.
func TestSavingATemporaryToolApprovesAndLogsIt(t *testing.T) {
	const tool = "wiki.pages.delete"
	w := newDecisionWorld(t, true)
	was := w.load().Connections["vaulted"]
	for i, edit := range []TemporaryEdit{offerFor(tool, time.Hour), offerFor(tool, 2*time.Hour), {Tool: tool}} {
		saved := w.saveTemporary(edit)
		if !slices.Equal(saved.Approval.Approved, []string{"vaulted"}) || saved.Warning != "" || len(w.waiting()) != 0 {
			t.Errorf("edit %d: approval %+v, warning %q, open %v", i, saved.Approval, saved.Warning, w.waiting())
		}
		conn := w.load().Connections["vaulted"]
		if want := edit.Span > 0; slices.Contains(w.offered("vaulted"), tool) != want {
			t.Errorf("edit %d: offered = %v, want %v", i, !want, want)
		}
		if edit.Span > 0 && conn.TemporaryTools[0].Until != LimitEnd(decisionEpoch, edit.Span) {
			t.Errorf("edit %d: %v", i, conn.TemporaryTools)
		}
		if !slices.Equal(conn.Effects, was.Effects) || conn.Tools != nil {
			t.Errorf("edit %d changed the selection: %+v", i, conn)
		}
		if got := strings.Count(w.log(), `"config.connection.change"`); got != i+1 {
			t.Errorf("edit %d: %d entries in the log, want %d:\n%s", i, got, i+1, w.log())
		}
	}
}

// What came into the file another way is never approved along with what a person sets, whichever of the two forms
// of a save approves: the one for a temporary tool or the form of the whole connection.
func TestSavingNeverReleasesATemporaryToolFromTheFile(t *testing.T) {
	const own, foreign = "wiki.pages.update", "wiki.pages.delete"
	soon, later := decisionEpoch.Add(time.Minute), decisionEpoch.Add(time.Hour)
	saveForm := func(w *decisionWorld) ApprovalResult {
		before, rev, err := w.svc.Load()
		if err != nil {
			t.Fatal(err)
		}
		after := before.Clone()
		conn := after.Connections["vaulted"]
		conn.Description, conn.Effects = "another reason", []config.Effect{config.EffectRead, config.EffectCreate}
		after.Connections["vaulted"] = conn
		open := SnapshotApprovals(w.v, before)
		if _, err := w.svc.SaveConfig(grantedProof(t), before, after, rev); err != nil {
			t.Fatal(err)
		}
		return w.svc.ApproveSaved(grantedProof(t), w.v, open, after, "vaulted")
	}
	for name, tamper := range map[string]func(c *config.Connection){
		"added":      func(c *config.Connection) { c.TemporaryTools = append(c.TemporaryTools, temporaryAt(foreign, later)) },
		"lengthened": func(c *config.Connection) { c.TemporaryTools = []config.TemporaryTool{temporaryAt(own, later)} },
		"effects":    func(c *config.Connection) { c.Effects = config.Effects() },
	} {
		for form, save := range map[string]func(w *decisionWorld) ApprovalResult{
			"another tool": func(w *decisionWorld) ApprovalResult {
				return w.saveTemporary(offerFor("wiki.spaces.create", time.Hour)).Approval
			},
			"the same tool":   func(w *decisionWorld) ApprovalResult { return w.saveTemporary(offerFor(own, 2*time.Hour)).Approval },
			"the end":         func(w *decisionWorld) ApprovalResult { return w.saveTemporary(TemporaryEdit{Tool: own}).Approval },
			"connection form": saveForm,
		} {
			if name == "effects" && form != "the end" {
				// Those effects offer the tools for good.
				continue
			}
			w := newDecisionWorld(t, true)
			w.edit("vaulted", func(c *config.Connection) { c.TemporaryTools = []config.TemporaryTool{temporaryAt(own, soon)} })
			w.approveAll()
			w.edit("vaulted", tamper)
			got := save(w)
			if len(got.Approved) != 0 || got.StayedOpen != "vaulted" || !slices.Contains(w.waiting(), "vaulted") {
				t.Errorf("%s, then %s: %+v, open %v", name, form, got, w.waiting())
			}
		}
	}
}

// The policy behind that save approves the named connection alone, whatever else opened at the same time.
func TestDirectNewlyOpenedApprovesOnlyTheNamedConnection(t *testing.T) {
	w := newDecisionWorld(t, true)
	cfg := w.load()
	cfg.Connections["second"] = config.Connection{Service: "svc", Credential: "vcred"}
	if err := w.store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	w.approveAll()
	before := SnapshotApprovals(w.v, w.load())
	for _, name := range []string{"vaulted", "second"} {
		w.edit(name, func(c *config.Connection) { c.Effects = []config.Effect{config.EffectCreate} })
	}
	res := ApproveAfterChange(grantedProof(t), w.v, before, w.load(), "vaulted", ApprovalDirectNewlyOpened)
	if !slices.Equal(res.Approved, []string{"vaulted"}) || !slices.Equal(w.waiting(), []string{"second"}) {
		t.Errorf("approved %v, open %v", res.Approved, w.waiting())
	}
}

func TestSavingATemporaryToolNeedsTheProofAndTheFileAsShown(t *testing.T) {
	w := newDecisionWorld(t, true)
	cfg, rev, err := w.svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	edit := offerFor("wiki.pages.delete", time.Hour)
	if _, err := w.svc.SaveTemporaryTools(AdminProof{}, cfg, rev, "vaulted", edit); err == nil || !strings.Contains(err.Error(), "passphrase") {
		t.Errorf("without a proof: %v", err)
	}
	w.edit("vaulted", func(c *config.Connection) { c.Description = "changed meanwhile" })
	if _, err := w.svc.SaveTemporaryTools(w.proof, cfg, rev, "vaulted", edit); !errors.Is(err, config.ErrConflict) {
		t.Errorf("over a changed file: %v", err)
	}
	if got := w.load().Connections["vaulted"].TemporaryTools; got != nil {
		t.Errorf("a refused save wrote %v", got)
	}
	if logs, _ := filepath.Glob(filepath.Join(w.dir, "*", "logs", "*.jsonl")); len(logs) != 0 {
		t.Errorf("a refused save was logged: %v", logs)
	}

	// Without an encrypted vault there is nothing to prove and nothing to approve, as for every other save.
	w = newDecisionWorld(t, false)
	w.proof = AdminProof{}
	if saved := w.saveTemporary(edit); len(saved.Approval.Approved) != 0 || saved.Approval.StayedOpen != "" ||
		!slices.Contains(w.offered("vaulted"), edit.Tool) {
		t.Errorf("without an encrypted vault: %+v", saved.Approval)
	}
}
