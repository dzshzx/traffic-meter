package history

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func date(y int, m time.Month, d int) Date { return Date{y, m, d} }

func TestReadTrafficMonitor(t *testing.T) {
	// The head of a real file: newest first, a count line, CRLF endings.
	in := "lines: \"5\"\r\n" +
		"2026/11/20 8969387/8329805\r\n" +
		"2026/11/19 20301047/18951477\r\n" +
		"2021/02/15 28128/534775\r\n" +
		"2019/03/01 1000\r\n" + // one total: counted as received
		"2019/03/01 24/0\r\n" + // the same day again: added up
		"2019/02/30 1/1\r\n" + // no such day
		"2019/03/02 0/0\r\n" + // no traffic
		"short\r\n" +
		"20xx/03/03 1/1\r\n"
	days, err := ReadTrafficMonitor(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []Day{
		{date(2019, 3, 1), 24 * 1024, 1000 * 1024},
		{date(2021, 2, 15), 28128 * 1024, 534775 * 1024},
		{date(2026, 11, 19), 20301047 * 1024, 18951477 * 1024},
		{date(2026, 11, 20), 8969387 * 1024, 8329805 * 1024},
	}
	if !reflect.DeepEqual(days, want) {
		t.Fatalf("got %+v\nwant %+v", days, want)
	}
}

func TestMergeKeepsTheLargerFigureAndIsIdempotent(t *testing.T) {
	s := New()
	s.Add(date(2026, 11, 20), 100, 50)
	s.Add(date(2026, 11, 18), 10, 10)
	in := []Day{
		{date(2026, 11, 20), 80, 70}, // down larger: raised to 100/70
		{date(2026, 11, 19), 5, 5},   // new
		{date(2026, 11, 18), 1, 1},   // smaller: kept
		{date(2026, 11, 17), 0, 0},   // empty: ignored
	}
	if r := s.Merge(in); r != (MergeResult{Added: 1, Raised: 1, Kept: 1}) {
		t.Fatalf("first merge %+v", r)
	}
	if r := s.Merge(in); r != (MergeResult{Kept: 3}) {
		t.Fatalf("second merge %+v", r)
	}
	if got := s.Get(date(2026, 11, 20)); got.Up != 100 || got.Down != 70 {
		t.Fatalf("today %+v", got)
	}
	if len(s.Days()) != 3 {
		t.Fatalf("len %d", len(s.Days()))
	}
}

func TestFileRoundTrip(t *testing.T) {
	s := New()
	s.Add(date(2026, 11, 20), 9184652288, 8529720320)
	s.Add(date(2021, 2, 15), 1, 2)
	var b bytes.Buffer
	if err := s.Write(&b); err != nil {
		t.Fatal(err)
	}
	want := "date,up_bytes,down_bytes\n2021-02-15,1,2\n2026-11-20,9184652288,8529720320\n"
	if b.String() != want {
		t.Fatalf("wrote %q", b.String())
	}
	back, err := Read(&b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Days(), s.Days()) {
		t.Fatalf("read back %+v", back.Days())
	}
}

func TestReadRejectsDamage(t *testing.T) {
	for _, in := range []string{
		"",
		"something else\n",
		header + "\n2026-11-20,1\n",
		header + "\n2026-13-20,1,1\n",
		header + "\n2026-11-20,-1,1\n",
		header + "\n2026-11-20,1,1\n2026-11-20,2,2\n",
	} {
		if _, err := Read(strings.NewReader(in)); err == nil {
			t.Errorf("Read(%q) succeeded", in)
		}
	}
}

func TestSaveKeepsABackupAndLoadFallsBackToIt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.csv")
	now := time.Date(2026, 11, 20, 23, 0, 0, 0, time.Local)

	if s, src, err := Load(path, now); err != nil || src != Empty || len(s.Days()) != 0 {
		t.Fatalf("missing file: %v %v %d", src, err, len(s.Days()))
	}
	s := New()
	s.Add(date(2026, 11, 19), 1, 1)
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	s.Add(date(2026, 11, 20), 2, 2)
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	if got, src, err := Load(path, now); err != nil || src != Primary || len(got.Days()) != 2 {
		t.Fatalf("primary: %v %v", src, err)
	}

	// A damaged file is set aside and the backup, one save older, is read.
	if err := os.WriteFile(path, []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, src, err := Load(path, now)
	if err != nil || src != Backup || len(got.Days()) != 1 {
		t.Fatalf("backup: %v %v %d", src, err, len(got.Days()))
	}
	if _, err := os.Stat(path + ".broken-20261120-230000"); err != nil {
		t.Fatalf("damaged file not set aside: %v", err)
	}

	// A crash between Save's two renames leaves only the backup.
	if err := os.Remove(path + ".broken-20261120-230000"); err != nil {
		t.Fatal(err)
	}
	if got, src, err := Load(path, now); err != nil || src != Backup || len(got.Days()) != 1 {
		t.Fatalf("only backup: %v %v", src, err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("left %s behind", e.Name())
		}
	}
}

func TestLoadReportsUnreadableData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.csv")
	if err := os.WriteFile(path, []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, src, err := Load(path, time.Now())
	if err == nil || src != Empty || s == nil || len(s.Days()) != 0 {
		t.Fatalf("got %v %v", src, err)
	}
}

func TestGroup(t *testing.T) {
	days := []Day{
		{date(2025, 12, 31), 1, 1}, // Wednesday
		{date(2026, 1, 1), 2, 2},   // Thursday
		{date(2026, 1, 3), 3, 3},   // Saturday
		{date(2026, 1, 4), 4, 4},   // Sunday
		{date(2026, 4, 1), 5, 5},
	}
	check := func(p Period, want []Row) {
		t.Helper()
		if got := Group(days, p, true); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v\nwant %+v", p.Name(), got, want)
		}
	}
	check(ByDay, []Row{
		{"2026/04/01 (星期三)", 5, 5},
		{"2026/01/04 (星期日)", 4, 4},
		{"2026/01/03 (星期六)", 3, 3},
		{"2026/01/01 (星期四)", 2, 2},
		{"2025/12/31 (星期三)", 1, 1},
	})
	check(ByWeek, []Row{
		{"2026/第 14 周", 5, 5},
		{"2026/第 2 周", 4, 4},
		{"2026/第 1 周", 5, 5},
		{"2025/第 53 周", 1, 1},
	})
	check(ByMonth, []Row{{"2026/04", 5, 5}, {"2026/01", 9, 9}, {"2025/12", 1, 1}})
	check(ByQuarter, []Row{{"2026/Q2", 5, 5}, {"2026/Q1", 9, 9}, {"2025/Q4", 1, 1}})
	check(ByYear, []Row{{"2026", 14, 14}, {"2025", 1, 1}})
}

func TestWeekStartingMonday(t *testing.T) {
	// 2026-01-04 is a Sunday: the last day of week 1 when weeks start on
	// Monday, the first of week 2 when they start on Sunday.
	if w := Week(date(2026, 1, 4), false); w != 1 {
		t.Fatalf("monday-first week %d", w)
	}
	if w := Week(date(2026, 1, 5), false); w != 2 {
		t.Fatalf("monday-first week %d", w)
	}
	if w := Week(date(2026, 1, 4), true); w != 2 {
		t.Fatalf("sunday-first week %d", w)
	}
}

func TestVersionCountsChanges(t *testing.T) {
	s := New()
	d := Date{2026, 11, 20}
	v := s.Version()
	s.Add(d, 0, 0)
	if s.Version() != v {
		t.Fatal("adding nothing changed the version")
	}
	s.Add(d, 1, 2)
	v = s.Version()
	if v == 0 {
		t.Fatal("adding traffic kept the version")
	}
	if s.Merge([]Day{{Date: d, Up: 1, Down: 1}}); s.Version() != v {
		t.Fatal("a merge that changed nothing changed the version")
	}
	if s.Merge([]Day{{Date: d, Up: 5, Down: 1}}); s.Version() == v {
		t.Fatal("a merge that raised a day kept the version")
	}
}

func TestDateOrderAndPeriods(t *testing.T) {
	ds := []Date{{2025, 12, 31}, {2026, 1, 1}, {2026, 1, 2}, {2026, 2, 1}}
	for i := range ds {
		for j := range ds {
			if ds[i].Before(ds[j]) != (i < j) {
				t.Errorf("%s before %s: %v", ds[i], ds[j], ds[i].Before(ds[j]))
			}
		}
	}
	for _, p := range Periods {
		if !p.Valid() {
			t.Errorf("%v not valid", p)
		}
	}
	if Period(-1).Valid() || Period(len(Periods)).Valid() {
		t.Error("an unknown period is valid")
	}
}
