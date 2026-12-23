package diagram

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	mostPacketRows      = 256
	mostBitsPerRow      = 128
	widestBit           = 4
	tallestUprightLabel = 10
	mostAcrossLines     = 3
	roomToBreakAWord    = 6
	packetBorderHue     = 1
)

type packetField struct {
	start, end int
	label      string
}

type packet struct {
	title           string
	fields          []packetField
	bitsPerRow      int
	descending      bool
	hideBitsNumbers bool
}

func parsePacket(src string) (*packet, error) {
	front, lines, err := frontMatterAndLines(src)
	if err != nil {
		return nil, err
	}
	p := &packet{title: frontTitle(front), bitsPerRow: 32, descending: frontValue(front, "bitOrder") == "descending",
		hideBitsNumbers: frontValue(front, "showBits") == "false"}
	if v, err := strconv.Atoi(frontValue(front, "bitsPerRow")); err == nil && v > 0 {
		p.bitsPerRow = min(v, mostBitsPerRow)
	}
	if len(lines) == 0 {
		return nil, errors.New("this packet is empty")
	}
	if header := strings.TrimRight(lines[0].text, ":;"); header != "packet" && header != "packet-beta" {
		return nil, cantRead(lines[0].text)
	}
	for i := 1; i < len(lines); i++ {
		if last, found, err := skipAccessible(lines, i); err != nil {
			return nil, err
		} else if found {
			i = last
			continue
		}
		l := uncomment(lines[i].text)
		if word, rest := firstWord(l); word == "title" {
			p.title = chartLabel(rest)
			continue
		}
		if err := p.read(l); err != nil {
			return nil, err
		}
	}
	if len(p.fields) == 0 {
		return nil, errors.New("this packet has no fields")
	}
	return p, nil
}

func (p *packet) bitNumber(s string) (int, bool) {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	return v, err == nil && v >= 0 && v <= mostPacketRows*mostBitsPerRow && !strings.ContainsAny(s, "+-")
}

func (p *packet) read(l string) error {
	bits, name, ok := strings.Cut(l, ":")
	name = strings.TrimSpace(name)
	if !ok || len(name) < 2 || name[0] != '"' && name[0] != '\'' || name[len(name)-1] != name[0] {
		return cantRead(l)
	}
	next := 0
	if n := len(p.fields); n > 0 {
		next = p.fields[n-1].end + 1
	}
	f := packetField{label: chartLabel(name[1 : len(name)-1])}
	if count, counted := strings.CutPrefix(strings.TrimSpace(bits), "+"); counted {
		n, ok := p.bitNumber(count)
		if !ok || n == 0 {
			return cantRead(l)
		}
		f.start, f.end = next, next+n-1
	} else {
		from, to, ranged := strings.Cut(bits, "-")
		start, ok := p.bitNumber(from)
		end := start
		if ranged && ok {
			end, ok = p.bitNumber(to)
		}
		if !ok {
			return cantRead(l)
		}
		f.start, f.end = start, end
	}
	switch {
	case f.start != next:
		return fmt.Errorf("bit %d should be next, not %d", next, f.start)
	case f.end < f.start:
		return errors.New("a field can't end before it starts")
	case f.end/p.bitsPerRow >= mostPacketRows:
		return errTooBig
	}
	p.fields = append(p.fields, f)
	return nil
}

func bitsThatFit(bitsPerRow, maxW int) int {
	for bitsPerRow > 1 && bitsPerRow*2+1 > maxW {
		if bitsPerRow%2 == 0 && bitsPerRow > 8 {
			bitsPerRow /= 2
		} else {
			bitsPerRow = max((maxW-1)/2, 1)
		}
	}
	return bitsPerRow
}

type packetPiece struct {
	first, last int
	x0, x1      int
	lines       []string
}

type packetLayout struct {
	bitsPerRow, bitW, w int
	numbered            bool
	rows                [][]packetPiece
	keys                []key
}

func (p *packet) layout(maxW int) *packetLayout {
	l := &packetLayout{bitsPerRow: bitsThatFit(p.bitsPerRow, maxW)}
	l.numbered = !p.hideBitsNumbers || l.bitsPerRow != p.bitsPerRow
	l.bitW = max(min((maxW-1)/l.bitsPerRow, widestBit), 2)
	last := p.fields[len(p.fields)-1].end
	l.w = min(last+1, l.bitsPerRow)*l.bitW + 1
	if p.descending {
		l.w = l.bitsPerRow*l.bitW + 1
	}
	l.rows = make([][]packetPiece, last/l.bitsPerRow+1)
	for _, f := range p.fields {
		for first := f.start; first <= f.end; {
			row := first / l.bitsPerRow
			piece := packetPiece{first: first, last: min(f.end, (row+1)*l.bitsPerRow-1)}
			column, bits := first%l.bitsPerRow, piece.last-first+1
			if p.descending {
				column = l.bitsPerRow - column - bits
			}
			piece.x0, piece.x1 = column*l.bitW, (column+bits)*l.bitW
			piece.lines = l.fitName(f.label, piece.x1-piece.x0-1)
			l.rows[row] = append(l.rows[row], piece)
			first = piece.last + 1
		}
	}
	return l
}

func (l *packetLayout) fitName(name string, room int) []string {
	if name == "" {
		return nil
	}
	across := wrap(name, room)
	switch {
	case longestWord(name) <= room && len(across) <= mostAcrossLines:
		return across
	case utf8.RuneCountInString(name) <= tallestUprightLabel && width(name) == utf8.RuneCountInString(name):
		return strings.Split(name, "")
	case room >= roomToBreakAWord:
		return across
	}
	at := len(l.keys)
	for i, k := range l.keys {
		if k.text == name {
			at = i
		}
	}
	mark := numberedMarks[at%len(numberedMarks) : at%len(numberedMarks)+1]
	if at == len(l.keys) {
		l.keys = append(l.keys, key{mark, packetBorderHue, name})
	}
	return []string{mark}
}

func rowHeight(pieces []packetPiece) int {
	h := 1
	for _, p := range pieces {
		h = max(h, len(p.lines))
	}
	return h
}

func drawPacket(src string, maxW int) (*Canvas, error) {
	p, err := parsePacket(src)
	if err != nil {
		return nil, err
	}
	l := p.layout(maxW)
	if len(l.keys) > len(numberedMarks) {
		return nil, errors.New("this packet has too many names to number")
	}
	numberRows := 0
	if l.numbered {
		numberRows = 1
	}
	h := 0
	for _, pieces := range l.rows {
		h += rowHeight(pieces) + 2 + numberRows
	}
	whole, c, err := newPage(p.title, l.keys, l.w, h, maxW)
	if err != nil {
		return nil, err
	}
	y := 0
	for _, pieces := range l.rows {
		if l.numbered {
			drawBitNumbers(c, y, pieces, p.descending)
			y++
		}
		y = drawPacketRow(c, y, pieces)
	}
	return whole, nil
}

func drawBitNumbers(c *Canvas, y int, pieces []packetPiece, descending bool) {
	for _, p := range pieces {
		left, right := p.first, p.last
		if descending {
			left, right = right, left
		}
		room := p.x1 - p.x0 - 1
		from, to := strconv.Itoa(left), strconv.Itoa(right)
		if len(from) <= room {
			c.text(p.x0+1, y, from, Muted, 0)
		}
		if left != right && len(from)+len(to) < room {
			c.text(p.x1-len(to), y, to, Muted, 0)
		}
	}
}

func drawPacketRow(c *Canvas, y int, pieces []packetPiece) (below int) {
	h := rowHeight(pieces)
	for _, p := range pieces {
		for x := p.x0 + 1; x < p.x1; x++ {
			c.put(x, y, "─", Border, packetBorderHue)
			c.put(x, y+h+1, "─", Border, packetBorderHue)
		}
		for _, x := range [2]int{p.x0, p.x1} {
			for row := 1; row <= h; row++ {
				c.put(x, y+row, "│", Border, packetBorderHue)
			}
		}
		for row, l := range p.lines {
			c.center(p.x0+1, y+1+(h-len(p.lines))/2+row, p.x1-p.x0-1, l, Text, 0)
		}
	}
	for _, p := range pieces {
		for _, corner := range [...]struct {
			x, y          int
			alone, shared string
		}{{p.x0, y, "┌", "┬"}, {p.x1, y, "┐", "┬"}, {p.x0, y + h + 1, "└", "┴"}, {p.x1, y + h + 1, "┘", "┴"}} {
			glyph := corner.alone
			if c.at(corner.x, corner.y).Ch != "" {
				glyph = corner.shared
			}
			c.put(corner.x, corner.y, glyph, Border, packetBorderHue)
		}
	}
	return y + h + 2
}
