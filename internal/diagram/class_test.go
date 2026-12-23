package diagram

import "testing"

func TestClassDocs(t *testing.T) {
	sweep(t, "class.mmd", Mermaid, nil)
	lostFromModel(t, "class.mmd")
}

func TestClassFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "notes", src: "classDiagram\nnote \"about everything\"\nnote for Duck \"can fly\"\nclass Duck", shows: []string{"about everything", "can fly"}},
		{name: "a note inside a namespace", src: "classDiagram\nnamespace zoo {\nclass Duck\nnote \"feathers\"\n}", shows: []string{"feathers", "zoo"}},
		{name: "a name in backticks", src: "classDiagram\n`Animal Class!` --> `Car Class`", shows: []string{"Animal Class!", "Car Class"}},
		{name: "an annotation on the class line", src: "classDiagram\nclass Shape <<interface>>", shows: []string{"«interface» Shape"}},
		{name: "nested generics", src: "classDiagram\nclass S{\n+get() List~List~int~~\n~hidden()\n}", shows: []string{"List<List<int>>", "~hidden()"}},
		{name: "a generic class stays one class", src: "classDiagram\nclass Square~Shape~\nSquare : +id int", shows: []string{"Square<Shape>", "+id int"}, hides: []string{" Square "}},
		{name: "a namespace label", src: "classDiagram\nnamespace Auth[\"Sign in\"] {\nclass A\n}", shows: []string{"Sign in"}, hides: []string{"Auth"}},
		{name: "a dotted namespace nests", src: "classDiagram\nnamespace Co.Eng {\nclass A\n}", shows: []string{"─ Co ─", "─ Eng ─"}},
		{name: "each lollipop is its own", src: "classDiagram\nA --() bar\nB --() bar\nclass A\nclass B", shows: []string{"bar", "●"}},
		{name: "attributes come before methods", src: "classDiagram\nclass A{\n+run()\n+int size\n}", shows: []string{"+int size │\n├"}},
		{name: "a comment after a relation", src: "classDiagram\nA --> B %% a remark", hides: []string{"remark"}},
		{name: "counts stay at their own end", src: "classDiagram\ndirection LR\nStudent \"1\" --> \"1..*\" Course : takes", shows: []string{"1 takes 1..*"}},
		{name: "a namespace without a brace", src: "classDiagram\nnamespace x\nclass A", refusal: "needs a name"},
		{name: "a class that never closes", src: "classDiagram\nclass A{\n+x", refusal: "closing"},
		{name: "words that are not a statement", src: "classDiagram\nA goes to B", refusal: "can't read"},
	})
}
