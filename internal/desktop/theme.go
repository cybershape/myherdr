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
	lightTerminal = terminalColors(terminal.LightTheme(), "#ffffff", "#1d2633", "#00765e")
	darkTerminal  = terminalColors(terminal.DarkTheme(), "#10141b", "#e1e8f2", "#69dfbf")
	background    = s.LightDark(lightTerminal.Background, darkTerminal.Background)
	foreground    = s.LightDark(lightTerminal.Foreground, darkTerminal.Foreground)
	accent        = s.LightDark(lightTerminal.Cursor, darkTerminal.Cursor)
	panel         = adaptive("#f5f7fa", "#171e28")
	border        = adaptive("#d5dce5", "#283342")
	muted         = adaptive("#506078", "#98a9bf")
	warning       = adaptive("#9a4512", "#f6b68a")
	selected      = adaptive("#d8f2eb", "#203d3e")
	expand        = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	single        = s.Of(s.MaxLines(1), s.Ellipsis("…"), s.MinWidth(0))
	clickable     = s.Of(s.Cursor(s.CursorPointer), s.Hover(s.Background(border)))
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
