package desktop

import (
	"fmt"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
)

func adaptive(light, dark string) s.Color {
	return s.LightDark(s.Hex(light), s.Hex(dark))
}

var (
	alabasterLight = &terminal.Theme{
		Background: s.Hex("#f7f7f7"), Foreground: s.Hex("#000000"),
		Cursor: s.Hex("#000000"), CursorText: s.Hex("#f7f7f7"),
		Selection: s.Hex("#4073cc"), SelectionText: s.Hex("#000000"),
		Palette: [16]s.Color{
			s.Hex("#000000"), s.Hex("#ba4b40"), s.Hex("#539a33"), s.Hex("#ab781a"),
			s.Hex("#4073cc"), s.Hex("#9538c8"), s.Hex("#4f8bb0"), s.Hex("#f7f7f7"),
			s.Hex("#8a8a8a"), s.Hex("#cd5648"), s.Hex("#6eac4a"), s.Hex("#c59707"),
			s.Hex("#5b8ed9"), s.Hex("#ab50d6"), s.Hex("#61a1be"), s.Hex("#ffffff"),
		},
	}
	darkTerminal       = terminalColors(terminal.DarkTheme(), "#10141b", "#e1e8f2", "#69dfbf")
	terminalBackground = s.LightDark(alabasterLight.Background, darkTerminal.Background)
	background         = s.LightDark(s.Hex("#ffffff"), darkTerminal.Background)
	foreground         = s.LightDark(s.Hex("#1d2633"), darkTerminal.Foreground)
	accent             = s.LightDark(s.Hex("#00765e"), darkTerminal.Cursor)
	panel              = adaptive("#f5f7fa", "#171e28")
	border             = adaptive("#d5dce5", "#283342")
	muted              = adaptive("#506078", "#98a9bf")
	warning            = adaptive("#9a4512", "#f6b68a")
	selected           = adaptive("#d8f2eb", "#203d3e")
	expand             = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	single             = s.Of(s.MaxLines(1), s.Ellipsis("…"), s.MinWidth(0))
	clickable          = s.Of(s.Cursor(s.CursorPointer), s.Hover(s.Background(border)))
)

func terminalColors(t *terminal.Theme, bg, fg, cursor string) *terminal.Theme {
	t.Background, t.Foreground, t.Cursor = s.Hex(bg), s.Hex(fg), s.Hex(cursor)
	return t
}

func (c *progressConn) UseTheme(theme *terminal.Theme) error {
	hex := func(v s.Color) string { return fmt.Sprintf("#%02x%02x%02x", v.R, v.G, v.B) }
	c.SetColors(hex(theme.Background), hex(theme.Foreground))
	return nil
}
