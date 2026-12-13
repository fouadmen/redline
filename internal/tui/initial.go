package tui

import "strings"

// Initials, as in old books: the first letter of a text, three lines tall.
// Upright strokes are thick and level ones thin, like a broad pen makes them.
var initials = func() map[byte][6]string {
	const art = `
A ..###.. .##.##. ##...## ####### ##...## ##...##
B ######. ##...## ######. ##...## ##...## ######.
C .###### ##..... ##..... ##..... ##..... .######
D ######. ##...## ##...## ##...## ##...## ######.
E ####### ##..... #####.. ##..... ##..... #######
F ####### ##..... #####.. ##..... ##..... ##.....
G .###### ##..... ##..... ##..### ##...## .######
H ##...## ##...## ####### ##...## ##...## ##...##
I .#####. ...##.. ...##.. ...##.. ...##.. .#####.
J ..##### .....## .....## .....## ##...## .#####.
K ##...## ##..##. #####.. ##..##. ##...## ##...##
L ##..... ##..... ##..... ##..... ##..... #######
M ##...## ###.### ####### ##.#.## ##...## ##...##
N ##...## ###..## ####.## ##.#### ##..### ##...##
O .#####. ##...## ##...## ##...## ##...## .#####.
P ######. ##...## ##...## ######. ##..... ##.....
Q .#####. ##...## ##...## ##.#.## ##..##. .###.##
R ######. ##...## ##...## ######. ##..##. ##...##
S .###### ##..... .#####. .....## .....## ######.
T ####### ..##... ..##... ..##... ..##... ..##...
U ##...## ##...## ##...## ##...## ##...## .#####.
V ##...## ##...## ##...## .##.##. ..###.. ...#...
W ##...## ##...## ##.#.## ####### ###.### ##...##
X ##...## .##.##. ..###.. ..###.. .##.##. ##...##
Y ##...## ##...## .##.##. ..###.. ..##... ..##...
Z ####### ....##. ...##.. ..##... .##.... #######`
	m := map[byte][6]string{}
	for _, l := range strings.Split(strings.TrimSpace(art), "\n") {
		f := strings.Fields(l)
		m[f[0][0]] = [6]string(f[1:])
	}
	return m
}()

const initialWidth = 7

// initial draws a letter in three lines, shaded from top to bottom.
func initial(c byte, from, to color) [3]line {
	px := initials[c&^0x20]
	var out [3]line
	for y := range 3 {
		top, low := from.mix(to, float64(y*2)/5), from.mix(to, float64(y*2+1)/5)
		for x := range initialWidth {
			a, b := px[y*2][x] == '#', px[y*2+1][x] == '#'
			switch {
			case a && b && top.isRGB():
				out[y].add("▀", style{fg: top, bg: low})
			case a && b:
				out[y].add("█", style{fg: top})
			case a:
				out[y].add("▀", style{fg: top})
			case b:
				out[y].add("▄", style{fg: low})
			default:
				out[y].add(" ", style{})
			}
		}
	}
	return out
}
