package diagram

import (
	"strings"
	"testing"
	"time"
)

func TestGantt(t *testing.T) {
	checkDrawing(t, `gantt
    title Plan
    dateFormat YYYY-MM-DD
    section Build
        Design     :done, d1, 2024-01-01, 7d
        Code       :crit, c1, after d1, 10d
        Ship       :milestone, after c1, 0d`, 60, `
Plan

           Jan 2024
           01            08            15
           ┬─────────────┬─────────────┬─────
Build      ┊             ┊             ┊
  Design   ▒▒▒▒▒▒▒▒▒▒▒▒▒▒┊             ┊
  Code   ! ┊             ████████████████████
  Ship     ┊             ┊             ┊    ◆

▒ done   ! critical   ◆ milestone`)
}

func TestGanttDates(t *testing.T) {
	day := func(s string) time.Time {
		d, ok := readISO(s)
		if !ok {
			t.Fatal(s)
		}
		return d
	}
	for _, c := range []struct{ name, src, from, to string }{
		{"after the latest", "a :a, 2024-01-01, 3d\nb :b, 2024-01-01, 5d\nx :x, after a b, 1d", "2024-01-06", "2024-01-07"},
		{"until the earliest", "a :a, 2024-01-09, 3d\nb :b, 2024-01-05, 5d\nx :x, 2024-01-01, until a b", "2024-01-01", "2024-01-05"},
		{"a later task", "x :x, after a, 1d\na :a, 2024-01-01, 2d", "2024-01-03", "2024-01-04"},
		{"where the last one ends", "a :2024-01-01, 2d\nb :3d", "2024-01-03", "2024-01-06"},
		{"weeks", "x :x, 2024-01-01, 2w", "2024-01-01", "2024-01-15"},
		{"a month from the 31st", "x :x, 2024-01-31, 1M", "2024-01-31", "2024-02-29"},
		{"a year and hours", "x :x, 2024-01-01, 1y", "2024-01-01", "2025-01-01"},
		{"weekends", "excludes weekends\nx :x, 2024-01-04, 3d", "2024-01-04", "2024-01-09"},
		{"friday weekends", "excludes weekends\nweekend friday\nx :x, 2024-01-04, 2d", "2024-01-04", "2024-01-08"},
		{"a named day", "excludes monday, 2024-01-03\nx :x, 2024-01-01, 2d\n", "2024-01-01", "2024-01-04"},
		{"a day kept", "excludes weekends\nincludes 2024-01-06\nx :x, 2024-01-05, 1d", "2024-01-05", "2024-01-06"},
		{"a written end", "excludes weekends\nx :x, 2024-01-05, 2024-01-07", "2024-01-05", "2024-01-07"},
		{"inclusive ends", "inclusiveEndDates\nx :x, 2024-01-05, 2024-01-07", "2024-01-05", "2024-01-08"},
		{"another format", "dateFormat DD/MM/YY\nx :x, 05/01/24, 1d", "2024-01-05", "2024-01-06"},
		{"named month", "dateFormat Do MMMM YYYY\nx :x, 2nd March 2024, 1d", "2024-03-02", "2024-03-03"},
	} {
		g, err := parseGantt("gantt\n" + c.src)
		if err == nil {
			err = g.schedule()
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		i, ok := g.ids["x"]
		if !ok {
			i = len(g.tasks) - 1
		}
		x := g.tasks[i]
		if !x.from.Equal(day(c.from)) || !x.to.Equal(day(c.to)) {
			t.Errorf("%s: %v to %v, want %s to %s", c.name, x.from, x.to, c.from, c.to)
		}
	}
}

func TestGanttAxisFormat(t *testing.T) {
	d := time.Date(2024, 3, 5, 14, 7, 9, 0, time.UTC)
	for spec, want := range map[string]string{
		"%Y-%m-%d": "2024-03-05", "%d/%m": "05/03", "%e %b": " 5 Mar", "%-d %B": "5 March", "%a %H:%M:%S": "Tue 14:07:09",
		"%I %p": "02 PM", "%j": "065", "%y q%q": "24 q1", "100%%": "100%", "%U %W %w": "09 10 2",
	} {
		if got := d3Format(spec, d); got != want {
			t.Errorf("%s gave %q, want %q", spec, got, want)
		}
	}
}

func TestGanttRefused(t *testing.T) {
	const head = "gantt\ndateFormat YYYY-MM-DD\n"
	checkRefused(t, map[string]string{
		"no tasks":                "gantt\ntitle nothing here",
		"no start":                head + "a :3d",
		"no such month":           head + "a :2024-13-01, 3d",
		"no such day":             head + "a :2024-02-30, 3d",
		"no such length":          head + "a :2024-01-01, 3dx",
		"ends before it starts":   head + "a :2024-01-01, 2023-01-01",
		"unknown id":              head + "a :after nobody, 3d",
		"tasks in a circle":       head + "a :a, after b, 3d\nb :b, after a, 3d",
		"too many parts":          head + "a :x, y, 2024-01-01, 3d",
		"not a task":              head + "just some words",
		"a word Mermaid rejects":  head + "excludes weekdays\na :2024-01-01, 3d",
		"too long":                head + "a :2024-01-01, 20000y",
		"past the last year":      head + "a :9999-12-01, 90d",
		"every day off":           head + "excludes monday tuesday wednesday thursday friday saturday sunday\na :2024-01-01, 3d",
		"too many tasks":          head + strings.Repeat("a :2024-01-01, 3d\n", maxTasks+1),
		"weekend starting monday": head + "weekend monday\na :2024-01-01, 3d",
		"clock times over years":  "gantt\ndateFormat HH:mm\na :00:00, 900000h",
	})
}

func TestGanttHugeInputsStayQuickAndSmall(t *testing.T) {
	began := time.Now()
	for name, src := range map[string]string{
		"ten thousand years":      "gantt\ndateFormat YYYY\na :0000, 9999y",
		"a tick each millisecond": "gantt\ndateFormat YYYY\ntickInterval 1millisecond\na :0000, 9999",
		"one millisecond":         "gantt\ndateFormat x\na :0, 1ms",
		"a huge tick interval":    "gantt\ndateFormat X\ntickInterval 999999999month\na :0, 90000000000",
		"a tick each second":      "gantt\ndateFormat HH:mm\ntickInterval 1second\na :00:00, 900000h",
		"millions of weekends":    "gantt\nexcludes weekends\na :2024-01-01, 2024-01-02\nb :2024-01-01, 9000y",
		"many long tasks":         "gantt\n" + strings.Repeat("a :2024-01-01, 3000d\n", 300),
	} {
		c, err := Mermaid(src, 100)
		if err == nil && (c.W > 100 || c.H > 2000) {
			t.Errorf("%s: %d by %d", name, c.W, c.H)
		}
	}
	if d := time.Since(began); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestGanttClockTimesOneDayLong(t *testing.T) {
	if _, err := Mermaid("gantt\ndateFormat HH:mm\ninclusiveEndDates\na :17:00, 17:00", 100); err != nil {
		t.Error(err)
	}
}

func TestGanttInvisibleAxisFormatStillFits(t *testing.T) {
	c, err := Mermaid("gantt\ndateFormat X\naxisFormat \x03\na :0,0", 100)
	if err != nil || c.W > 100 {
		t.Fatalf("%v %v", err, c)
	}
}

func TestGanttLongMarkerNameWraps(t *testing.T) {
	const name = "a very important deadline that everyone in the building knows"
	checkAtEveryWidth(t, "marker", "gantt\nShip :2024-01-01, 9d\n"+name+" :vert, 2024-01-05, 1d", "Ship", name)
}

func BenchmarkGantt(b *testing.B) { benchmarkExample(b, "gantt/sections.mmd") }

func TestGanttExamples(t *testing.T) {
	checkExamplesAtEveryWidth(t, "gantt", func(t *testing.T, src string) []string {
		g, err := parseGantt(src)
		if err != nil {
			t.Fatal(err)
		}
		texts := append([]string{g.title}, g.sections...)
		for _, task := range g.tasks {
			texts = append(texts, task.name)
		}
		return texts
	})
}
