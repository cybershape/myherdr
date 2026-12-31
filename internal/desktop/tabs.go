package desktop

import (
	"slices"

	"myherdr/internal/core"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
)

type tab struct {
	core.Session
	term             *terminal.Terminal
	disconnected     bool
	problem          string
	lost             bool
	shell            terminal.ShellStatus
	notice, progress string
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
	if t != nil && a.windowActive && !t.disconnected {
		a.markSeen(t.Address)
	}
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
	a.attach(item, prev, true)
}

func (a *app) attach(item core.Session, prev *tab, activate bool) {
	item.ReportedDir = ""
	t := &tab{Session: item}
	update := func(fn func()) {
		a.post(func() {
			if a.ctx.Err() != nil || !slices.Contains(a.tabs, t) || t.disconnected {
				return
			}
			fn()
			a.changed()
		})
	}
	conn := a.client.NewStream(a.ctx, item.Address, core.AttachOptions{
		History: a.history, Background: background, Foreground: foreground,
	})
	theme := terminal.DarkTheme()
	theme.Background = s.Hex(background)
	theme.Foreground = s.Hex(foreground)
	theme.Cursor = accent
	term, err := terminal.New(terminal.Options{
		Conn: &progressConn{Stream: conn, onProgress: func(value string) {
			update(func() { t.progress = value })
		}},
		Theme:            theme,
		DarkTheme:        theme,
		NoClipboardWrite: !a.clipboardWrite,
		ClipboardRead:    terminal.ClipboardDeny,
		Font:             terminalFont(a.fonts.Peek()),
		OnTitle: func(title string) {
			update(func() { t.Title = title; a.syncSession(t.Session) })
		},
		OnDirChange: func(dir string) {
			update(func() { t.ReportedDir = dir; a.syncSession(t.Session) })
		},
		OnNotify: func(title, body string) {
			message := plainText(title + " " + body)
			if message != "" {
				update(func() { t.notice = message })
			}
		},
		OnShellStatus: func(status terminal.ShellStatus) {
			update(func() { t.shell = status })
		},
		OnExit: func(_ int) {
			update(func() {
				t.disconnected = true
				if err := conn.AttachError(); err != nil {
					t.problem = err.Error()
				}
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
	if activate {
		a.activate(t)
	}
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
