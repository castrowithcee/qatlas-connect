package accessrequest

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// A temporary tool counts as offered while it runs and can be requested again from its end on.
func TestATemporaryToolIsRequestableAgainAfterItsEnd(t *testing.T) {
	const tool = "fake.pages.delete"
	for _, name := range []string{"listed", "reader"} {
		f := newFixture(t)
		conn := f.cfg.Connections[name]
		conn.TemporaryTools = []config.TemporaryTool{{Tool: tool, Until: config.FormatActiveUntil(epoch.Add(time.Hour))}}
		f.cfg.Connections[name] = conn

		if _, err := Check(f.env, name, []string{tool}); err == nil || !strings.Contains(err.Error(), "already offered") {
			t.Errorf("%s: before the end: %v", name, err)
		}
		f.env.Now = epoch.Add(time.Hour)
		if _, err := Check(f.env, name, []string{tool}); err != nil {
			t.Errorf("%s: after the end: %v", name, err)
		}
		if got := f.add(t, name, tool); len(got.New) != 1 {
			t.Errorf("%s: outcome %+v", name, got)
		}
	}
}
