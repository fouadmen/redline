package diagram

import "strings"

func splitFrontMatter(src string) (front, body string) {
	if t := strings.TrimSpace(src); strings.HasPrefix(t, "---\n") {
		if i := strings.Index(t[4:], "\n---"); i >= 0 {
			return t[4 : 4+i], t[4+i+4:]
		}
	}
	return "", src
}

func frontMatterTitle(src string) string {
	front, _ := splitFrontMatter(src)
	for line := range strings.SplitSeq(front, "\n") {
		if value, ok := strings.CutPrefix(line, "title:"); ok {
			return label(strings.Trim(strings.TrimSpace(value), `'`))
		}
	}
	return ""
}

func indentedLines(src string) []string {
	_, body := splitFrontMatter(reDirective().ReplaceAllString(src, ""))
	var out []string
	open := false
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimRight(line, " \t\r")
		t := strings.TrimSpace(line)
		_, spoken := screenReaderText(t)
		switch {
		case open:
			out[len(out)-1] = joinWrapped(out[len(out)-1], t)
		case t == "" || strings.HasPrefix(t, "%%") || spoken:
			continue
		default:
			out = append(out, line)
		}
		last := out[len(out)-1]
		open = (strings.Count(last, `"`)%2 == 1 || dataContinues(last)) && len(last) < 4000
	}
	return out
}

func drawsFrontMatterTitle(kind string) bool {
	switch kind {
	case "graph", "flowchart", "flowchart-elk", "stateDiagram", "stateDiagram-v2", "erDiagram", "classDiagram", "classDiagram-v2",
		"sequenceDiagram", "pie", "mindmap", "gitGraph", "kanban", "block", "block-beta", "requirementDiagram",
		"C4Context", "C4Container", "C4Component", "C4Dynamic", "C4Deployment", "architecture", "architecture-beta":
		return true
	}
	return false
}
