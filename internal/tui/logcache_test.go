package tui

import (
	"strings"
	"testing"
)

// TestLogTabsComputeOnceUntilTheRowsChange draws each summary tab twice, which computes once, and then changes the
// rows by a search, a filter and a load, each of which computes anew.
func TestLogTabsComputeOnceUntilTheRowsChange(t *testing.T) {
	for _, tab := range []struct {
		name string
		open func(*Model)
	}{
		{"details", func(m *Model) { m.setLogTab(logTabDetails) }},
		{"sessions", func(m *Model) { m.logs.stats, m.logs.sessions = true, true }},
		{"activity", func(m *Model) { deliver(m, m.setLogTab(logTabActivity)) }},
	} {
		t.Run(tab.name, func(t *testing.T) {
			f := newLogFixture(t)
			f.appendSession("session-1", "wiki.pages.list", "success", 10, 20)
			f.appendSession("session-1", "wiki.pages.read", "success", 10, 20)
			m := f.model(true, f.localToday())
			tab.open(m)
			before := m.logs.derived.computed
			expect := func(step string, computed int) string {
				t.Helper()
				m.render()
				view := m.render()
				if got := m.logs.derived.computed - before; got != computed {
					t.Fatalf("%s: computed %d times, want %d", step, got, computed)
				}
				return view
			}
			all := expect("drawn", 1)
			m.logs.list.Act(actSearch)
			m.logs.list.Paste("pages.read")
			if found := expect("searched", 2); found == all {
				t.Errorf("the search left the view unchanged:\n%s", found)
			}
			m.logs.list.Reset()
			expect("search cleared", 3)
			m.logs.filters[logFilterTool] = "wiki.pages.read"
			m.logs.applyFilters()
			if filtered := expect("filtered", 4); filtered == all {
				t.Errorf("the filter left the view unchanged:\n%s", filtered)
			}
			m.logs.filters[logFilterTool] = ""
			f.appendSession("session-1", "wiki.pages.list", "success", 10, 20)
			deliver(m, m.loadLogs())
			loaded := expect("loaded", 5)
			if tab.name == "activity" && !strings.Contains(loaded, "Calls 3") || loaded == all {
				t.Errorf("the load left the numbers unchanged:\n%s", loaded)
			}
		})
	}
}
