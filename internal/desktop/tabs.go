package desktop

import (
	"slices"

	"myherdr/internal/core"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
)

type tab struct {
	core.Session
	term         *terminal.Terminal
	disconnected bool
	problem      string
}

func (a *app) find(address string) *tab {
	for _, t := range a.tabs {
		if t.Address == address {
			return t
		}
	}
	return nil
}

func (a *app) activate(t *tab) {
	if a.active.Peek() == t && t != nil {
		a.focused.Focus()
		return
	}
	a.active.Set(t)
}

func (a *app) open(item core.Session) {
	prev := a.find(item.Address)
	if prev != nil && !prev.disconnected {
		a.activate(prev)
		return
	}
	t := &tab{Session: item}
	conn := a.client.NewStream(a.ctx, item.Address, core.AttachOptions{
		History: a.history, Background: background, Foreground: foreground,
	})
	theme := terminal.DarkTheme()
	theme.Background = s.Hex(background)
	theme.Foreground = s.Hex(foreground)
	theme.Cursor = accent
	term, err := terminal.New(terminal.Options{
		Conn:             conn,
		Theme:            theme,
		DarkTheme:        theme,
		NoClipboardWrite: true,
		Font:             terminalFont(a.fonts.Peek()),
		OnExit: func(_ int) {
			a.post(func() {
				if a.ctx.Err() != nil || !slices.Contains(a.tabs, t) {
					return
				}
				t.disconnected = true
				if err := conn.AttachError(); err != nil {
					t.problem = err.Error()
				}
				a.changed()
				a.refresh()
			})
		},
	})
	if err != nil {
		conn.Close()
		a.actionErr = err.Error()
		a.changed()
		return
	}
	a.actionErr = ""
	t.term = term
	if prev != nil {
		a.tabs[slices.Index(a.tabs, prev)] = t
		prev.term.Close()
	} else {
		a.tabs = append(a.tabs, t)
	}
	a.activate(t)
	a.changed()
}

func (a *app) closeTab(t *tab) {
	i := slices.Index(a.tabs, t)
	if i < 0 {
		return
	}
	a.tabs = slices.Delete(a.tabs, i, i+1)
	if t == a.active.Peek() {
		var next *tab
		if len(a.tabs) > 0 {
			next = a.tabs[min(i, len(a.tabs)-1)]
		}
		a.activate(next)
	}
	t.term.Close()
	a.changed()
}

func (a *app) cycle(delta int) {
	n := len(a.tabs)
	if n == 0 {
		return
	}
	i := slices.Index(a.tabs, a.active.Peek())
	a.activate(a.tabs[(i+delta+n)%n])
}
