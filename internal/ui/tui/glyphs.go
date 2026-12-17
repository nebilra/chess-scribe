package tui

import "strings"

// glyphWidth is the width of a run of 5x5 glyphs with one blank column between
// characters.
func glyphWidth(text string) int {
	n := len([]rune(text))
	if n == 0 {
		return 0
	}
	return n*6 - 1
}

func wordmarkWidth(text string, scale int) int {
	if scale < 1 {
		scale = 1
	}
	n := len([]rune(text))
	if n == 0 {
		return 0
	}
	return n*6*scale - scale
}

func drawGlyphs(c *canvas, x, y int, text string, s style) {
	drawWordmark(c, x, y, text, 1, s)
}

// drawWordmark renders the 5x5 block font at an integer scale. The brand uses
// scale 2 on a standard 80x24 terminal so the product name reads as a wordmark
// rather than a caption.
func drawWordmark(c *canvas, x, y int, text string, scale int, s style) {
	if scale < 1 {
		scale = 1
	}
	for i, r := range []rune(strings.ToUpper(text)) {
		glyph, ok := glyphs[r]
		if !ok {
			glyph = glyphUnknown
		}
		ox := x + i*6*scale
		for row, line := range glyph {
			for col, pixel := range line {
				if pixel != '#' {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						c.set(ox+col*scale+dx, y+row*scale+dy, '█', s)
					}
				}
			}
		}
	}
}

var glyphUnknown = [5]string{
	"#####",
	"#...#",
	"#...#",
	"#...#",
	"#####",
}

// glyphs is a 5x5 block font. Lowercase input is uppercased before lookup.
var glyphs = map[rune][5]string{
	'A': {".###.", "#...#", "#####", "#...#", "#...#"},
	'B': {"####.", "#...#", "####.", "#...#", "####."},
	'C': {".###.", "#....", "#....", "#....", ".###."},
	'D': {"####.", "#...#", "#...#", "#...#", "####."},
	'E': {"#####", "#....", "####.", "#....", "#####"},
	'F': {"#####", "#....", "####.", "#....", "#...."},
	'G': {".###.", "#....", "#..##", "#...#", ".###."},
	'H': {"#...#", "#...#", "#####", "#...#", "#...#"},
	'I': {"#####", "..#..", "..#..", "..#..", "#####"},
	'J': {"..###", "...#.", "...#.", "#..#.", ".##.."},
	'K': {"#...#", "#..#.", "###..", "#..#.", "#...#"},
	'L': {"#....", "#....", "#....", "#....", "#####"},
	'M': {"#...#", "##.##", "#.#.#", "#...#", "#...#"},
	'N': {"#...#", "##..#", "#.#.#", "#..##", "#...#"},
	'O': {".###.", "#...#", "#...#", "#...#", ".###."},
	'P': {"####.", "#...#", "####.", "#....", "#...."},
	'Q': {".###.", "#...#", "#.#.#", "#..#.", ".##.#"},
	'R': {"####.", "#...#", "####.", "#..#.", "#...#"},
	'S': {".####", "#....", ".###.", "....#", "####."},
	'T': {"#####", "..#..", "..#..", "..#..", "..#.."},
	'U': {"#...#", "#...#", "#...#", "#...#", ".###."},
	'V': {"#...#", "#...#", "#...#", ".#.#.", "..#.."},
	'W': {"#...#", "#...#", "#.#.#", "##.##", "#...#"},
	'X': {"#...#", ".#.#.", "..#..", ".#.#.", "#...#"},
	'Y': {"#...#", ".#.#.", "..#..", "..#..", "..#.."},
	'Z': {"#####", "...#.", "..#..", ".#...", "#####"},
	'0': {".###.", "#..##", "#.#.#", "##..#", ".###."},
	'1': {"..#..", ".##..", "..#..", "..#..", ".###."},
	'2': {".###.", "#...#", "..##.", ".#...", "#####"},
	'3': {"####.", "....#", ".###.", "....#", "####."},
	'4': {"#...#", "#...#", "#####", "....#", "....#"},
	'5': {"#####", "#....", "####.", "....#", "####."},
	'6': {".###.", "#....", "####.", "#...#", ".###."},
	'7': {"#####", "....#", "...#.", "..#..", "..#.."},
	'8': {".###.", "#...#", ".###.", "#...#", ".###."},
	'9': {".###.", "#...#", ".####", "....#", ".###."},
	'=': {".....", "#####", ".....", "#####", "....."},
	'+': {".....", "..#..", ".###.", "..#..", "....."},
	':': {".....", "..#..", ".....", "..#..", "....."},
	',': {".....", ".....", ".....", "..#..", ".#..."},
	'#': {".#.#.", "#####", ".#.#.", "#####", ".#.#."},
	'-': {".....", ".....", "#####", ".....", "....."},
	'.': {".....", ".....", ".....", ".....", "..#.."},
}

// brandGlyphs is a taller, more detailed set used only for the product
// wordmark. The compact 5x5 font stays for clocks and scores, where height is
// scarcer than width.
var brandGlyphs = map[rune][7]string{
	'S': {".####", "#....", "#....", ".###.", "....#", "....#", "####."},
	'C': {".####", "#....", "#....", "#....", "#....", "#....", ".####"},
	'R': {"####.", "#...#", "#...#", "####.", "#..#.", "#...#", "#...#"},
	'I': {"#####", "..#..", "..#..", "..#..", "..#..", "..#..", "#####"},
	'B': {"####.", "#...#", "#...#", "####.", "#...#", "#...#", "####."},
	'E': {"#####", "#....", "#....", "####.", "#....", "#....", "#####"},
	'X': {"#...#", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", "#...#"},
}

var brandUnknown = [7]string{
	"#####",
	"#...#",
	"#...#",
	"#...#",
	"#...#",
	"#...#",
	"#####",
}

func brandWidth(text string) int {
	n := len([]rune(text))
	if n == 0 {
		return 0
	}
	return n*6 - 1
}

func drawBrandScaled(c *canvas, x, y int, text string, scale int, s style) {
	if scale < 1 {
		scale = 1
	}
	for i, r := range []rune(strings.ToUpper(text)) {
		glyph, ok := brandGlyphs[r]
		if !ok {
			glyph = brandUnknown
		}
		ox := x + i*6*scale
		for row, line := range glyph {
			for col, pixel := range line {
				if pixel != '#' {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						c.set(ox+col*scale+dx, y+row*scale+dy, '█', s)
					}
				}
			}
		}
	}
}
