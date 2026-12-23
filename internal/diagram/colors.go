package diagram

import (
	"strconv"
	"strings"
)

const namedColors = " aqua=00ffff azure=f0ffff beige=f5f5dc black=000000 blue=0000ff brown=a52a2a coral=ff7f50" +
	" crimson=dc143c cyan=00ffff darkblue=00008b darkgray=a9a9a9 darkgreen=006400 darkgrey=a9a9a9 darkorange=ff8c00" +
	" darkred=8b0000 fuchsia=ff00ff gold=ffd700 gray=808080 green=008000 grey=808080 hotpink=ff69b4 indigo=4b0082" +
	" khaki=f0e68c lavender=e6e6fa lightblue=add8e6 lightcyan=e0ffff lightgray=d3d3d3 lightgreen=90ee90" +
	" lightgrey=d3d3d3 lightpink=ffb6c1 lightyellow=ffffe0 lime=00ff00 magenta=ff00ff maroon=800000 navy=000080" +
	" olive=808000 orange=ffa500 orchid=da70d6 pink=ffc0cb plum=dda0dd purple=800080 red=ff0000 royalblue=4169e1" +
	" salmon=fa8072 silver=c0c0c0 skyblue=87ceeb slategray=708090 steelblue=4682b4 tan=d2b48c teal=008080" +
	" tomato=ff6347 turquoise=40e0d0 violet=ee82ee white=ffffff yellow=ffff00 "

func color(s string) uint32 {
	name := strings.ToLower(s)
	if i := strings.Index(namedColors, " "+name+"="); i >= 0 && name != "" {
		s = namedColors[i+len(name)+2 : i+len(name)+8]
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 || len(s) == 4 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) < 6 {
		return 0
	}
	v, err := strconv.ParseUint(s[:6], 16, 32)
	if err != nil {
		return 0
	}
	return uint32(v) | RGBFlag
}
