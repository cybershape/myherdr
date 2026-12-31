package desktop

import s "github.com/egoist/mygo/style"

const (
	background = "#10141b"
	foreground = "#e1e8f2"
)

var (
	panel     = s.Hex("#171e28")
	border    = s.Hex("#283342")
	accent    = s.Hex("#69dfbf")
	muted     = s.Hex("#98a9bf")
	warning   = s.Hex("#f6b68a")
	selected  = s.Hex("#203d3e")
	expand    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	single    = s.Of(s.MaxLines(1), s.Ellipsis("…"), s.MinWidth(0))
	clickable = s.Of(s.Cursor(s.CursorPointer), s.Hover(s.Background(border)))
)
