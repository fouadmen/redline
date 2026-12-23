package diagram

func titled(c *Canvas, title string, maxW int) *Canvas {
	if title == "" || c == nil {
		return c
	}
	wide := max(c.W, min(width(title), max(maxW, 20)))
	lines := wrapName(title, wide, wide)
	out := newCanvas(wide, len(lines)+1+c.H)
	for y, line := range lines {
		out.text(0, y, line, Strong, 0)
	}
	out.copyFrom(c, 0, len(lines)+1, NoTint)
	return out
}
