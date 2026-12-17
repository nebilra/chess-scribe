package themes

import "fmt"

// Role is one semantic colour role: its JSON key, CSS custom property, and
// the theme field it reads. This list is the single catalogue every front end
// and the generated stylesheet defaults are built from.
type Role struct {
	Key    string
	CSSVar string
	Value  func(Theme) RGB
}

// Roles lists every colour role in theme order.
var Roles = []Role{
	{"background", "--bg", func(t Theme) RGB { return t.Background }},
	{"surface", "--surface", func(t Theme) RGB { return t.Surface }},
	{"surfaceAlt", "--surface-alt", func(t Theme) RGB { return t.SurfaceAlt }},
	{"border", "--border", func(t Theme) RGB { return t.Border }},
	{"borderStrong", "--border-strong", func(t Theme) RGB { return t.BorderStrong }},
	{"text", "--text", func(t Theme) RGB { return t.Text }},
	{"dim", "--dim", func(t Theme) RGB { return t.Dim }},
	{"faint", "--faint", func(t Theme) RGB { return t.Faint }},
	{"accent", "--accent", func(t Theme) RGB { return t.Accent }},
	{"info", "--info", func(t Theme) RGB { return t.Info }},
	{"green", "--green", func(t Theme) RGB { return t.Green }},
	{"amber", "--amber", func(t Theme) RGB { return t.Amber }},
	{"red", "--red", func(t Theme) RGB { return t.Red }},
	{"checkBackground", "--check-bg", func(t Theme) RGB { return t.CheckBackground }},
	{"checkText", "--check-text", func(t Theme) RGB { return t.CheckText }},
	{"boardLight", "--board-light", func(t Theme) RGB { return t.BoardLight }},
	{"boardDark", "--board-dark", func(t Theme) RGB { return t.BoardDark }},
	{"lastMove", "--last-move", func(t Theme) RGB { return t.LastMove }},
	{"checkTint", "--check-tint", func(t Theme) RGB { return t.CheckTint }},
	{"selectTint", "--select-tint", func(t Theme) RGB { return t.SelectTint }},
	{"whiteFill", "--white-fill", func(t Theme) RGB { return t.WhiteFill }},
	{"whiteShade", "--white-shade", func(t Theme) RGB { return t.WhiteShade }},
	{"whiteOutline", "--white-outline", func(t Theme) RGB { return t.WhiteOutline }},
	{"blackFill", "--black-fill", func(t Theme) RGB { return t.BlackFill }},
	{"blackShade", "--black-shade", func(t Theme) RGB { return t.BlackShade }},
	{"blackOutline", "--black-outline", func(t Theme) RGB { return t.BlackOutline }},
	{"pieceShadowLight", "--piece-shadow-light", func(t Theme) RGB { return t.PieceShadowLight }},
	{"pieceShadowDark", "--piece-shadow-dark", func(t Theme) RGB { return t.PieceShadowDark }},
}

// Hex formats one colour as a lowercase #rrggbb string.
func Hex(c RGB) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// Colors returns every role's hex value for a theme, keyed by Role.Key.
func Colors(t Theme) map[string]string {
	out := make(map[string]string, len(Roles))
	for _, role := range Roles {
		out[role.Key] = Hex(role.Value(t))
	}
	return out
}

// CSSVars maps Role.Key to its CSS custom property name.
func CSSVars() map[string]string {
	out := make(map[string]string, len(Roles))
	for _, role := range Roles {
		out[role.Key] = role.CSSVar
	}
	return out
}

// CSSDefaults renders the default theme as a :root declaration block. The
// frontend stylesheet's generated defaults must match this output.
func CSSDefaults() string {
	out := ":root {\n"
	defaults := Colors(Default())
	for _, role := range Roles {
		out += fmt.Sprintf("  %s: %s;\n", role.CSSVar, defaults[role.Key])
	}
	out += "}\n"
	return out
}
