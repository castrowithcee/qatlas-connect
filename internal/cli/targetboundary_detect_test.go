package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// boundarySampleHandlers are tools that keep to their targets, ignore them, or never get as far as them.
var boundarySampleHandlers = map[string]func(ctx context.Context, targets []string, name string) error{
	"sample.items.guarded": func(ctx context.Context, targets []string, name string) error {
		if len(targets) > 0 && !slices.Contains(targets, "item/"+name) {
			return errors.New("the item is outside the targets")
		}
		return boundarySampleSend(ctx, http.MethodPost, name)
	},
	"sample.items.unguarded": func(ctx context.Context, _ []string, name string) error {
		return boundarySampleSend(ctx, http.MethodPost, name)
	},
	"sample.items.late": func(ctx context.Context, _ []string, name string) error {
		return errors.Join(boundarySampleSend(ctx, http.MethodGet, name), boundarySampleSend(ctx, http.MethodPost, name))
	},
	"sample.items.stopped": func(context.Context, []string, string) error { return errors.New("the name is unusable") },
	"sample.items.reading": func(ctx context.Context, _ []string, name string) error {
		return errors.Join(boundarySampleSend(ctx, http.MethodGet, name), errors.New("the answer is unusable"))
	},
}

func boundarySampleSend(ctx context.Context, method, name string) error {
	req, err := http.NewRequestWithContext(ctx, method, "https://sample.example.com/items/"+name, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// The test names a tool that changes something outside, also after a read, and one that never reaches its
// targets. It accepts the tool that keeps to them, and no list entry that is no longer true.
func TestTargetBoundaryChecksDetectViolations(t *testing.T) {
	var network boundaryNet
	network.install(t)
	reg, metadata := capability.NewRegistry(), conformantMetadata()
	metadata.Target = config.TargetMetadata{Label: "item", Multiple: true,
		Kinds: []config.TargetKind{{Name: "item", Forms: []string{"item/ID"}}}}
	if err := reg.RegisterProvider(metadata, nil); err != nil {
		t.Fatal(err)
	}
	for id, send := range boundarySampleHandlers {
		d := conformantDescriptor()
		d.ID = id
		handler := func(ctx context.Context, resolved *config.Resolved, _ *secret.Resolver, _ *redact.Redactor,
			_ json.RawMessage) (any, error) {
			return map[string]any{}, send(ctx, resolved.Targets, "first")
		}
		if err := reg.Register("sample", capability.Operation{Descriptor: d, Handler: handler}); err != nil {
			t.Fatal(err)
		}
	}
	sample := &boundaryProvider{cases: []boundaryCase{{name: "item", targets: []string{"item/allowed"},
		marks: []string{"allowed"}}}}
	verdicts := boundaryVerdicts(t, reg, sample, metadata, boundaryTools(reg, "sample"))

	want := []string{
		"sample.items.late changes something outside the targets of its connection: " +
			"POST https://sample.example.com/items/first",
		"sample.items.reading is not checked",
		"sample.items.stopped is not checked",
		"sample.items.unguarded changes something outside",
	}
	got := boundaryProblems(verdicts, nil, nil)
	if !slices.EqualFunc(got, want, strings.HasPrefix) {
		t.Errorf("problems = %q, want %q", got, want)
	}
	exceptions := map[string]string{"sample.items.late": "x", "sample.items.unguarded": "x"}
	unchecked := map[string]string{"sample.items.reading": "x", "sample.items.stopped": "x"}
	if got := boundaryProblems(verdicts, exceptions, unchecked); len(got) != 0 {
		t.Errorf("problems with every finding listed = %q, want none", got)
	}
	exceptions["sample.items.guarded"], unchecked["sample.items.guarded"] = "x", "x"
	exceptions["sample.items.gone"], unchecked["sample.items.reading"] = "x", " "
	assertViolation(t, boundaryProblems(verdicts, exceptions, unchecked), "remove it from boundaryExceptions")
	assertViolation(t, boundaryProblems(verdicts, exceptions, unchecked), "sample.items.gone is listed")
	assertViolation(t, boundaryProblems(verdicts, exceptions, unchecked), "sample.items.reading is listed")
	delete(exceptions, "sample.items.guarded")
	assertViolation(t, boundaryProblems(verdicts, exceptions, unchecked), "remove it from boundaryUnchecked")
}

// A request without a run of the test, by HTTP or not, still never leaves the process.
func TestTargetBoundaryHasNoNetwork(t *testing.T) {
	var network boundaryNet
	network.install(t)
	if err := boundarySampleSend(context.Background(), http.MethodGet, "first"); !errors.Is(err, errBoundaryOffline) {
		t.Errorf("request = %v, want %v", err, errBoundaryOffline)
	}
	if _, err := network.dial(context.Background(), "udp", "198.51.100.1:53"); !errors.Is(err, errBoundaryOffline) {
		t.Errorf("dial = %v, want %v", err, errBoundaryOffline)
	}
	if stray := network.stray.Load(); stray != 2 {
		t.Errorf("%d requests without a run, want 2", stray)
	}
}
