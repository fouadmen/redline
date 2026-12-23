package diagram

import "testing"

func TestJourney(t *testing.T) {
	checkDrawing(t, "journey\n title Tea\n section Morning\n Boil: 4: Me, Cat\n Pour: 2", 60, `
Tea

         score    who
Morning
  Boil   ●●●●○ 4  Me, Cat
  Pour   ●●○○○ 2`)
}

func TestJourneyRefused(t *testing.T) {
	checkRefused(t, map[string]string{
		"no tasks":       "journey\n title x",
		"no score":       "journey\n Boil",
		"word as score":  "journey\n Boil: high",
		"score too high": "journey\n Boil: 6: Me",
		"score below 0":  "journey\n Boil: -1",
		"a fourth part":  "journey\n Boil: 3: Me: extra",
	})
}

func BenchmarkJourney(b *testing.B) { benchmarkExample(b, "journey/working-day.mmd") }

func TestJourneyExamples(t *testing.T) {
	checkExamplesAtEveryWidth(t, "journey", func(t *testing.T, src string) []string {
		j, err := parseJourney(src)
		if err != nil {
			t.Fatal(err)
		}
		texts := append([]string{j.title}, j.sections...)
		for _, task := range j.tasks {
			texts = append(append(texts, task.name), task.actors...)
		}
		return texts
	})
}
