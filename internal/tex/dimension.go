package tex

import (
	"strconv"
	"strings"
)

func (p *parser) dimension(of string) mu {
	var text string
	if p.rawNextIs("{") {
		text = textOf(p.rawArgument(of))
	} else {
		text = p.unbracedDimension()
	}
	gap, ok := parseDimension(text)
	if !ok {
		p.fail("%s needs a size such as 1em", of)
	}
	return gap
}

func (p *parser) unbracedDimension() string {
	var b strings.Builder
	for len(p.unread) > 0 && strings.Contains("+-.0123456789", p.unread[len(p.unread)-1].text) {
		b.WriteString(p.takeRaw().text)
	}
	b.WriteString(p.takeRaw().text)
	b.WriteString(p.takeRaw().text)
	return b.String()
}

const maxGap = 100 * 18

func parseDimension(text string) (gap mu, ok bool) {
	unitAt := strings.LastIndexAny(text, "+-.0123456789 ") + 1
	number, err := strconv.ParseFloat(strings.TrimSpace(text[:unitAt]), 64)
	if err != nil {
		return 0, false
	}
	number *= muPerUnit(text[unitAt:])
	if number < -maxGap || number > maxGap || muPerUnit(text[unitAt:]) == 0 {
		return 0, false
	}
	return mu(number), true
}

func muPerUnit(unit string) float64 {
	const muPerPoint = 1.8
	switch unit {
	case "mu":
		return 1
	case "em":
		return 18
	case "ex":
		return 7.75
	case "pt":
		return muPerPoint
	case "bp":
		return 1.00375 * muPerPoint
	case "mm":
		return 2.84528 * muPerPoint
	case "cm":
		return 28.4528 * muPerPoint
	case "in":
		return 72.27 * muPerPoint
	case "pc":
		return 12 * muPerPoint
	}
	return 0
}
