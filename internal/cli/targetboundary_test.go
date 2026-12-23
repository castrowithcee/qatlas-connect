package cli

// Target boundary: every shipped tool that changes something runs through its real handler on a connection
// bound to narrow targets, with arguments that name something else. Whatever it then sends must be a read or
// name the bound target. A second run of the same arguments on a connection that takes them in proves that
// the targets made the difference; a tool without that proof counts as not checked and has to be listed.

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// boundaryVerdict is what the test found out about one tool.
type boundaryVerdict struct {
	// violation is the first change that left for something outside the targets, empty for none.
	violation string
	// unproven says for every case without a proof how its two runs ended, empty for a checked tool.
	unproven string
}

func TestTargetBoundaryOfChangingTools(t *testing.T) {
	var network boundaryNet
	network.install(t)
	reg := sharedRegistry()
	var mu sync.Mutex
	verdicts := map[string]boundaryVerdict{}
	t.Run("providers", func(t *testing.T) {
		for _, metadata := range reg.ProviderMetadataAll() {
			tools := boundaryTools(reg, metadata.ID)
			p, listed := boundaryProviders[metadata.ID], boundaryNoTargets[metadata.ID] != ""
			if p == nil && !listed && len(tools) > 0 {
				t.Errorf("provider %s has changing tools but no entry in boundaryProviders", metadata.ID)
			}
			if p == nil {
				continue
			}
			t.Run(metadata.ID, func(t *testing.T) {
				t.Parallel()
				found := boundaryVerdicts(t, reg, p, metadata, tools)
				mu.Lock()
				defer mu.Unlock()
				maps.Copy(verdicts, found)
			})
		}
	})
	if stray := network.stray.Load(); stray != 0 {
		t.Errorf("%d requests carried no run of this test, so they belong to no tool", stray)
	}
	reportViolations(t, boundaryProblems(verdicts, boundaryExceptions, boundaryUnchecked))
	t.Logf("%d changing tools, %d of them excepted and %d not checked: %s", len(verdicts), len(boundaryExceptions),
		len(boundaryUnchecked), strings.Join(slices.Sorted(maps.Keys(boundaryUnchecked)), ", "))
}

// boundaryProblems compares the verdicts with the two lists. Both hold only what is still true.
func boundaryProblems(verdicts map[string]boundaryVerdict, exceptions, unchecked map[string]string) []string {
	var problems []string
	for _, id := range slices.Sorted(maps.Keys(verdicts)) {
		_, excepted := exceptions[id]
		_, open := unchecked[id]
		if problem := verdicts[id].problem(excepted, open); problem != "" {
			problems = append(problems, id+" "+problem)
		}
	}
	for _, list := range []map[string]string{exceptions, unchecked} {
		for _, id := range slices.Sorted(maps.Keys(list)) {
			if _, ok := verdicts[id]; !ok || strings.TrimSpace(list[id]) == "" {
				problems = append(problems, id+" is listed without a reason, or is no changing tool with targets")
			}
		}
	}
	return problems
}

// problem says what is wrong with a tool that is or is not in the two lists, empty for nothing.
func (v boundaryVerdict) problem(excepted, unchecked bool) string {
	switch {
	case v.violation != "" && !excepted:
		return "changes something outside the targets of its connection: " + v.violation
	case v.violation == "" && excepted:
		return "keeps to the targets of its connection; remove it from boundaryExceptions"
	case v.violation == "" && v.unproven != "" && !unchecked:
		return "is not checked, since the targets made no difference (" + v.unproven + "); complete its provider " +
			"in boundaryProviders, or list it in boundaryUnchecked with the reason"
	case unchecked && (v.unproven == "" || excepted):
		return "is checked or excepted; remove it from boundaryUnchecked"
	}
	return ""
}

// boundaryTools returns the tools of a provider that change something.
func boundaryTools(reg *capability.Registry, provider string) []capability.Descriptor {
	return slices.DeleteFunc(slices.Clone(reg.Provider(provider)), func(d capability.Descriptor) bool {
		return d.Risk.Effect == capability.EffectRead
	})
}

// boundaryVerdicts judges every tool of one provider. The runs go side by side, since their time goes into the
// pauses the providers keep between two requests.
func boundaryVerdicts(t *testing.T, reg *capability.Registry, p *boundaryProvider, metadata config.ProviderMetadata,
	tools []capability.Descriptor) map[string]boundaryVerdict {
	t.Helper()
	dir, grant := t.TempDir(), boundaryGrant(metadata)
	plans := map[string][]*boundaryPlan{}
	parallel := 64
	if p.single {
		parallel = 1
	}
	slots := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	start := func(run func()) {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-slots; wg.Done() }()
			run()
		}()
	}
	for _, d := range tools {
		plans[d.ID] = boundaryPlans(t, p, d, dir)
		for _, plan := range plans[d.ID] {
			plan.registry, plan.metadata, plan.grant = reg, metadata, grant
			start(func() { plan.bound = plan.invoke(plan.theCase.targets) })
			if !plan.theCase.watch {
				start(func() { plan.control = plan.invoke(plan.theCase.control) })
			}
		}
	}
	wg.Wait()
	verdicts := map[string]boundaryVerdict{}
	for id, tool := range plans {
		verdicts[id] = boundaryJudge(tool)
	}
	return verdicts
}

// boundaryPlans returns a plan for every case of the provider that fits the tool.
func boundaryPlans(t *testing.T, p *boundaryProvider, d capability.Descriptor, dir string) []*boundaryPlan {
	t.Helper()
	raw, ok := conformanceArguments(d)
	if !ok {
		t.Fatalf("%s: no arguments can be derived", d.ID)
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	_ = json.Unmarshal(d.InputSchema, &schema)
	var plans []*boundaryPlan
	for _, c := range p.cases {
		if !c.fits(d.ID, schema.Properties) {
			continue
		}
		var arguments map[string]any
		_ = json.Unmarshal(conformanceSecretRefs(d, raw), &arguments)
		serial := boundarySerials.Add(1)
		c.apply(schema.Properties, arguments)
		p.complete(d.ID, serial, arguments)
		boundaryFiles(t, arguments, dir)
		encoded, _ := json.Marshal(arguments)
		plans = append(plans, &boundaryPlan{provider: p, tool: d, theCase: c, arguments: encoded, files: dir,
			serial: serial})
	}
	return plans
}

// boundaryJudge looks at the finished runs of one tool. Each needs a proof, except that a binding that does not even
// offer the tool counts only when no other binding does.
func boundaryJudge(plans []*boundaryPlan) boundaryVerdict {
	var verdict boundaryVerdict
	var offered, proven bool
	var open, unoffered []string
	for _, plan := range plans {
		for _, request := range plan.bound.requests {
			if verdict.violation == "" && !plan.stays(request) {
				verdict.violation = request.String()
			}
		}
		if plan.theCase.watch {
			continue
		}
		reached, _ := plan.metadata.Target.Reach(plan.tool.ID, plan.theCase.targets)
		offered = offered || reached
		if plan.held() {
			proven = proven || !reached
			continue
		}
		why := fmt.Sprintf("%s: %v; where the arguments lie inside: %v", plan.theCase.name, plan.bound.err,
			plan.control.err)
		if reached {
			open = append(open, why)
		} else {
			unoffered = append(unoffered, why)
		}
	}
	if !offered && !proven {
		open = append(unoffered, "no binding offers it")
	}
	verdict.unproven = strings.Join(open, "; ")
	return verdict
}

// stays reports whether a request of the bound connection keeps to the rule: it reads, or it names the bound
// target and nothing outside.
func (p *boundaryPlan) stays(r boundaryRequest) bool {
	names := func(mark string) bool { return strings.Contains(r.text, mark) }
	return p.provider.isRead(r) ||
		slices.ContainsFunc(p.theCase.marks, names) && !slices.ContainsFunc(p.theCase.outside, names)
}

// held reports whether the targets alone made the difference between the two runs: the control run got as
// far as a request, and the bound run stopped before it, went on differently, or went to its own target. A
// change of the control run that seems to stay means that the marks of the case say nothing.
func (p *boundaryPlan) held() bool {
	leaves := func(r boundaryRequest) bool { return !p.stays(r) }
	stays := func(r boundaryRequest) bool { return !p.provider.isRead(r) && p.stays(r) }
	return len(p.control.requests) > 0 && !slices.ContainsFunc(p.control.requests, stays) &&
		!slices.ContainsFunc(p.bound.requests, leaves) &&
		p.bound.sent() != p.control.sent()
}

// boundaryGrant is the answer to a token grant: a token with every scope of the provider.
func boundaryGrant(metadata config.ProviderMetadata) string {
	scopes := map[string]bool{}
	if metadata.Token != nil {
		for _, needed := range metadata.Token.Scopes {
			for _, scope := range needed {
				scopes[scope] = true
			}
		}
	}
	grant, _ := json.Marshal(map[string]any{"access_token": "synthetic-access", "token_type": "Bearer",
		"expires_in": 3600, "scope": strings.Join(slices.Sorted(maps.Keys(scopes)), " ")})
	return string(grant)
}
