package invokelog

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// tearLastLine cuts the last line of the day file in half, as a crash while writing would.
func tearLastLine(t *testing.T, path string) {
	t.Helper()
	lines := readLines(t, path)
	last := lines[len(lines)-1]
	lines[len(lines)-1] = last[:len(last)/2]
	if err := os.WriteFile(path, bytes.Join(lines, []byte("\n")), fileMode); err != nil {
		t.Fatal(err)
	}
}

func wantDamaged(t *testing.T, report Report, date string) {
	t.Helper()
	if report.Broken {
		t.Fatalf("report = %+v, want an intact chain", report)
	}
	for _, d := range report.Days {
		if d.Date == date && d.Damaged == 1 && d.Problem == "" && d.Changed == 0 {
			return
		}
	}
	t.Fatalf("report = %+v, want one damaged line on %s", report, date)
}

// parsedLines names the lines that parse, in order: the operation of an entry, the kind of a marker.
func parsedLines(t *testing.T, dir string, checker Checker) []string {
	t.Helper()
	days, err := VerifyLines(dir, checker, "", "")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range days {
		for _, l := range d.Lines {
			if l.Parsed {
				out = append(out, l.Entry.Operation+l.Entry.Kind)
			}
		}
	}
	return out
}

func TestAppendDocumentsATornLastLine(t *testing.T) {
	t0 := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		signed bool
		next   time.Time
		date   string
	}{
		{"same day", false, t0.Add(time.Hour), "2026-03-01"},
		{"next day", false, t0.Add(24 * time.Hour), "2026-03-01"},
		{"signed", true, t0.Add(time.Hour), "2026-03-01"},
		{"signed next day", true, t0.Add(24 * time.Hour), "2026-03-01"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			logger, moveTo := clockAt(t0)
			logger.opts.Dir, logger.opts.RetentionDays = logsDir(dir), 90
			var checker Checker
			if tc.signed {
				key, _ := testKey(t)
				logger, moveTo = signedLogger(t, dir, key, t0)
				checker = key
			}
			mustAppend(t, logger, "op.one")
			mustAppend(t, logger, "op.two")
			tearLastLine(t, filepath.Join(logsDir(dir), "2026-03-01.jsonl"))
			moveTo(tc.next)
			mustAppend(t, logger, "op.three")
			wantDamaged(t, verifyWith(t, dir, checker), tc.date)
			mustAppend(t, logger, "op.four")
			report := verifyWith(t, dir, checker)
			wantDamaged(t, report, tc.date)
			ops := parsedLines(t, dir, checker)
			want := []string{"op.one", KindDamage, "op.three", "op.four"}
			if len(ops) != len(want) {
				t.Fatalf("lines = %v, want %v", ops, want)
			}
			for i := range want {
				if ops[i] != want[i] {
					t.Fatalf("lines = %v, want %v", ops, want)
				}
			}
			got := 0
			for _, d := range report.Days {
				got += d.Entries
			}
			if got != 3 {
				t.Fatalf("entries = %d, want 3 beside the marker", got)
			}
		})
	}
}

func TestAppendDocumentsATornLastLineAfterRetention(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	logger, moveTo := clockAt(t0)
	logger.opts.Dir, logger.opts.RetentionDays = logsDir(dir), 5
	mustAppend(t, logger, "op.one")
	tearLastLine(t, filepath.Join(logsDir(dir), "2026-03-01.jsonl"))
	moveTo(t0.AddDate(0, 0, 30))
	mustAppend(t, logger, "op.two")
	report := verifyWith(t, dir, nil)
	if report.Broken {
		t.Fatalf("report = %+v, want an intact chain", report)
	}
	if _, err := os.Stat(filepath.Join(logsDir(dir), "2026-03-01.jsonl")); err == nil {
		t.Fatal("the torn day survived retention")
	}
}

func TestChangedLineInTheMiddleStaysBroken(t *testing.T) {
	dir := t.TempDir()
	logger, _ := clockAt(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC))
	logger.opts.Dir = logsDir(dir)
	for _, op := range []string{"op.one", "op.two", "op.three"} {
		mustAppend(t, logger, op)
	}
	path := filepath.Join(logsDir(dir), "2026-03-01.jsonl")
	lines := readLines(t, path)
	lines[1] = bytes.Replace(lines[1], []byte("op.two"), []byte("op.evil"), 1)
	writeLines(t, path, lines)
	if report := verifyWith(t, dir, nil); !report.Broken {
		t.Fatalf("report = %+v, want a broken chain", report)
	}
}

func TestUnreadableLineWithoutMarkerStaysBroken(t *testing.T) {
	dir := t.TempDir()
	logger, _ := clockAt(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC))
	logger.opts.Dir = logsDir(dir)
	mustAppend(t, logger, "op.one")
	mustAppend(t, logger, "op.two")
	tearLastLine(t, filepath.Join(logsDir(dir), "2026-03-01.jsonl"))
	report := verifyWith(t, dir, nil)
	if !report.Broken || report.Days[0].Problem != "a line does not parse as a log entry" {
		t.Fatalf("report = %+v, want the torn line reported as broken", report)
	}
}

func TestDailyActivityMarksADamagedDay(t *testing.T) {
	dir := t.TempDir()
	logger, _ := clockAt(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC))
	logger.opts.Dir = logsDir(dir)
	mustAppend(t, logger, "op.one")
	mustAppend(t, logger, "op.two")
	tearLastLine(t, filepath.Join(logsDir(dir), "2026-03-01.jsonl"))
	mustAppend(t, logger, "op.three")
	days, err := VerifyLines(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range DailyActivity(days, "", "") {
		if a.Damaged && !a.Altered && a.Calls == 2 {
			return
		}
	}
	t.Fatalf("activity = %+v, want a damaged day that is not altered", DailyActivity(days, "", ""))
}
