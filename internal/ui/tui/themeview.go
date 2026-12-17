package tui

import (
	"errors"
	"fmt"
	"io"

	"github.com/patrix/chess-scribe/internal/ui/tui/themes"
)

const (
	themeMinWidth  = 56
	themeMinHeight = 18
)

// ThemePicker previews themes as the selection moves. Enter keeps the selected
// theme; Esc restores the original. The caller persists the returned ID.
func ThemePicker(session *Session, current string) (string, error) {
	if session == nil {
		return "", errors.New("tui: no theme session")
	}
	list := themes.All()
	if current == "" {
		current = themes.Default().ID
	}
	original := current
	selected := 0
	for i, item := range list {
		if item.ID == current {
			selected = i
			break
		}
	}
	if list[selected].ID != current {
		original = list[selected].ID
	}
	if !SetTheme(list[selected].ID) {
		return "", fmt.Errorf("tui: unknown theme %q", current)
	}

	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderThemeView(width, height, selected))
	}
	render()

	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				SetTheme(original)
				return original, nil
			}
			switch key.Code {
			case KeyCtrlC, KeyCtrlD:
				SetTheme(original)
				return original, ErrQuit
			case KeyEsc:
				SetTheme(original)
				return original, nil
			case KeyEnter:
				return list[selected].ID, nil
			case KeyUp, KeyLeft:
				selected = themeStep(selected, -1, len(list))
				SetTheme(list[selected].ID)
				render()
			case KeyDown, KeyRight:
				selected = themeStep(selected, 1, len(list))
				SetTheme(list[selected].ID)
				render()
			case KeyRune:
				switch key.Rune {
				case 'k', 'K', 'h', 'H':
					selected = themeStep(selected, -1, len(list))
					SetTheme(list[selected].ID)
					render()
				case 'j', 'J', 'l', 'L':
					selected = themeStep(selected, 1, len(list))
					SetTheme(list[selected].ID)
					render()
				case 'q', 'Q':
					SetTheme(original)
					return original, nil
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

func themeStep(index, delta, total int) int {
	if total <= 0 {
		return 0
	}
	return (index + delta + total) % total
}

func renderThemeView(width, height, selected int) string {
	return renderThemeCanvas(width, height, selected).String()
}

func renderThemeCanvas(width, height, selected int) *canvas {
	c := newCanvas(width, height)
	list := themes.All()
	if width < themeMinWidth || height < themeMinHeight {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, fmt.Sprintf("Need at least %dx%d for themes.", themeMinWidth, themeMinHeight), styleDim)
		return c
	}

	l := computeLayout(width, height)
	activeName := ""
	if selected >= 0 && selected < len(list) {
		activeName = list[selected].Name
	}
	drawHeader(c, l, "APPEARANCE", "choose a theme · preview applies live", activeName, styleFaint)

	top := 2
	heightAvail := l.footerY - top - 1
	if heightAvail < 8 {
		heightAvail = 8
	}
	innerX, innerW := 2, width-4
	leftW := innerW * 38 / 100
	if leftW < 22 {
		leftW = 22
	}
	if leftW > 34 {
		leftW = 34
	}
	gap := 3
	rightX := innerX + leftW + gap
	rightW := innerW - leftW - gap

	drawThemeList(c, innerX, top, leftW, heightAvail, list, selected)
	drawThemePreview(c, rightX, top, rightW, heightAvail, list, selected)
	drawFooter(c, l,
		"Theme changes apply to every screen and are saved locally.",
		"↑↓/jk or ←→/hl preview · Enter save · Esc cancel", "")
	return c
}

func drawThemeList(c *canvas, x, y, w, h int, list []themes.Theme, selected int) {
	if w < 12 || h < 4 {
		return
	}
	c.fill(x, y, w, h, activeTheme.Surface)
	c.box(x, y, w, h, styleLine)
	c.background(activeTheme.Surface)
	defer c.background(activeTheme.Background)

	c.text(x+2, y, " THEMES ", styleHeader)
	visible := h - 2
	if visible < 1 {
		visible = 1
	}
	offset := 0
	if selected >= visible {
		offset = selected - visible + 1
	}
	if offset > len(list)-visible {
		offset = len(list) - visible
	}
	if offset < 0 {
		offset = 0
	}

	for i := 0; i < visible; i++ {
		index := offset + i
		if index >= len(list) {
			break
		}
		row := y + 1 + i
		if index == selected {
			c.fill(x+1, row, w-2, 1, activeTheme.SurfaceAlt)
			c.background(activeTheme.SurfaceAlt)
			c.set(x+1, row, '▌', styleAccent)
			c.textN(x+3, row, w-5, list[index].Name, styleSelectedAccent)
			c.background(activeTheme.Surface)
			continue
		}
		c.set(x+1, row, '·', styleFaint)
		c.textN(x+3, row, w-5, list[index].Name, styleNone)
	}
	if offset > 0 {
		c.set(x+w-2, y+1, '↑', styleDim)
	}
	if offset+visible < len(list) {
		c.set(x+w-2, y+h-2, '↓', styleDim)
	}
}

func drawThemePreview(c *canvas, x, y, w, h int, list []themes.Theme, selected int) {
	if w < 12 || h < 4 || selected < 0 || selected >= len(list) {
		return
	}
	item := list[selected]
	c.fill(x, y, w, h, activeTheme.Surface)
	c.box(x, y, w, h, styleLine)
	c.background(activeTheme.Surface)
	defer c.background(activeTheme.Background)

	c.text(x+2, y, " PREVIEW ", styleHeader)
	innerX := x + 2
	innerW := w - 4
	bottom := y + h - 2

	row := y + 1
	if row > bottom {
		return
	}
	c.textN(innerX, row, innerW, item.Name, styleAccent)
	note := item.ID
	if item.ID == themes.Default().ID {
		note += " · default"
	}
	if innerW >= len([]rune(item.Name))+1+len([]rune(note)) {
		c.textRight(innerX+innerW, row, note, styleFaint)
	}

	row += 2
	if row > bottom {
		return
	}
	drawSection(c, innerX, row, innerW, "text")
	row++
	samples := []struct {
		text string
		s    style
	}{
		{"✓ e4 — exact", styleGreen},
		{"! Nf3 — missing check", styleAmber},
		{"✗ Nd2 — ambiguous", styleRed},
		{"hint · knight on b1", styleInfo},
	}
	for _, sample := range samples {
		if row > bottom {
			return
		}
		c.textN(innerX, row, innerW, sample.text, sample.s)
		row++
	}

	row++
	if row > bottom {
		return
	}
	drawSection(c, innerX, row, innerW, "palette")
	row++
	if row <= bottom {
		drawPaletteSwatches(c, innerX, row, innerW, "ui", []rgb{
			activeTheme.Surface, activeTheme.SurfaceAlt, activeTheme.Border,
			activeTheme.Accent, activeTheme.Info, activeTheme.Green,
			activeTheme.Amber, activeTheme.Red,
		})
		row++
	}
	if row <= bottom {
		drawPaletteSwatches(c, innerX, row, innerW, "board", []rgb{
			activeTheme.BoardLight, activeTheme.BoardDark, activeTheme.LastMove,
			activeTheme.CheckTint, activeTheme.SelectTint, activeTheme.WhiteFill,
			activeTheme.BlackFill,
		})
	}
}

func drawPaletteSwatches(c *canvas, x, y, w int, label string, colors []rgb) {
	c.textN(x, y, 6, label, styleFaint)
	sx := x + 6
	for _, color := range colors {
		if sx+1 >= x+w {
			return
		}
		c.glyph(sx, y, ' ', color, color)
		c.glyph(sx+1, y, ' ', color, color)
		sx += 2
	}
}
