package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
)

func TestLogsShowATornLineAsDamagedAndItsMarker(t *testing.T) {
	f := newLogFixture(t)
	for _, op := range []string{"op.one", "op.two", "op.three"} {
		f.append("cli", "", op, "wiki", "success")
	}
	f.edit(f.today(), func(lines [][]byte) [][]byte {
		lines[2] = lines[2][:len(lines[2])/2]
		return lines
	})
	f.append("cli", "", "op.four", "wiki", "success")
	m := f.model(true, f.localToday())
	m.Update(tea.WindowSizeMsg{Width: 130, Height: 30})

	view := m.render()
	if bar := barLine(view); !strings.Contains(bar, "⚠ damaged") || strings.Contains(bar, "✗ altered") {
		t.Errorf("the bar does not show the day damaged:\n%s", view)
	}
	for op, want := range map[string]string{
		"op.two": "✓ verified", "(unreadable line)": "⚠ damaged", "op.four": "✓ verified",
		"damaged line closed": "✓ verified",
	} {
		if line := rowLine(t, view, op); !strings.Contains(line, want) {
			t.Errorf("row %s = %q, want %s", op, line, want)
		}
	}
	press(t, m, "down", "down", "enter")
	for _, want := range []string{"⚠ damaged", "a marker after it"} {
		if detail := m.render(); !strings.Contains(detail, want) {
			t.Errorf("detail lacks %q:\n%s", want, detail)
		}
	}
}

func TestLogStatusDamagedRanksBetweenUnverifiedAndGap(t *testing.T) {
	if !(logUnverified < logDamaged && logDamaged < logGap) {
		t.Fatal("damaged must be worse than unverified and better than a gap")
	}
	line := invokelog.LineResult{Chain: invokelog.ChainDamaged}
	if got := statusOf(line); got != logDamaged {
		t.Errorf("statusOf(damaged line) = %v, want damaged", got)
	}
}

func TestHeatCellMarksADamagedDay(t *testing.T) {
	day := invokelog.DayActivity{Date: "2026-03-01", Calls: 2, Damaged: true}
	glyph, _ := heatGlyphSet().cell(day, 1, "2026-01-01")
	if glyph != heatGlyphSet().damaged || glyph == heatGlyphSet().altered {
		t.Errorf("glyph = %q, want the damaged one", glyph)
	}
	day.Gap = true
	if glyph, _ := heatGlyphSet().cell(day, 1, "2026-01-01"); glyph != heatGlyphSet().gap {
		t.Errorf("glyph = %q, want the gap, which is worse", glyph)
	}
	if legend := heatLegendMarks(); !strings.Contains(legend, glyph+" damaged") {
		t.Errorf("legend = %q, want the damaged mark explained", legend)
	}
}
