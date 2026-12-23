package diagram

import "testing"

func TestTimeline(t *testing.T) {
	checkDrawing(t, "timeline\n title Web\n 1991 : HTML\n 1996 : CSS : JavaScript", 60, `
Web

1991      1996
━━●━━━━━━━━●━━━━━━▶
  │        │
HTML      CSS
       JavaScript`)
	checkDrawing(t, "timeline TD\n section Early\n 1991 : HTML\n 1996 : CSS\n      : JavaScript", 60, `
── Early ──

1991 ●  HTML
     │
1996 ●  CSS
     │  JavaScript`)
}

func TestTimelineRefused(t *testing.T) {
	checkRefused(t, map[string]string{
		"nothing":                  "timeline\n title x",
		"unknown direction":        "timeline sideways\n 1 : a",
		"event before any period":  "timeline\n : a",
		"no space after the colon": "timeline\n 10:30 : lunch",
		"colon in a section name":  "timeline\n section a: b\n 1 : a",
	})
}

func BenchmarkTimeline(b *testing.B) { benchmarkExample(b, "timeline/sections.mmd") }

func TestTimelineExamples(t *testing.T) {
	checkExamplesAtEveryWidth(t, "timeline", func(t *testing.T, src string) []string {
		tl, err := parseTimeline(src)
		if err != nil {
			t.Fatal(err)
		}
		texts := append([]string{tl.title}, tl.sections...)
		for _, p := range tl.periods {
			texts = append(texts, p.name)
			texts = append(texts, p.events...)
		}
		return texts
	})
}
