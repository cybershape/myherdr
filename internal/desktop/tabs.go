package desktop

import (
	"reflect"
	"slices"

	"myherdr/internal/core"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type tab struct {
	layout  core.SpaceTab
	current *terminalPane
}

type terminalPane struct {
	core.Session
	owner            *tab
	view             ui.Element
	term             *terminal.Terminal
	disconnected     bool
	problem          string
	lost             bool
	shell            terminal.ShellStatus
	notice, progress string
}

func (a *app) find(address string) *terminalPane { return a.panes[address] }

func (a *app) redrawPanes() {
	a.layoutRevision.Set(a.layoutRevision.Peek() + 1)
}

func (a *app) activate(t *terminalPane) {
	prev := a.active.Peek()
	if t != nil {
		if a.windowActive && !t.disconnected {
			a.markSeen(t.Address)
		}
		t.owner.current = t
		a.scrollTarget = t.Address
	}
	a.active.Set(t)
	if t != nil && prev != nil && prev.owner == t.owner && t.view.Valid() {
		t.view.Focus()
	} else {
		a.redrawPanes()
	}
}

func (a *app) open(item core.Session) {
	if a.finished[item.Address] || item.State == "finished" {
		return
	}
	prev := a.find(item.Address)
	if prev != nil && !prev.disconnected {
		a.activate(prev)
		return
	}
	if a.unavailable[item.Host()] {
		a.actionErr = a.hostName(item.Host()) + " 当前不可用"
		a.changed()
		return
	}
	a.actionErr = ""
	if prev != nil {
		a.reattach(prev, item)
	} else {
		group := &tab{}
		group.current = a.attach(item, group)
		if group.current == nil {
			return
		}
		a.tabs = append(a.tabs, group)
		a.syncTabs()
	}
	a.activate(a.find(item.Address))
	a.changed()
}

func (a *app) reattach(prev *terminalPane, item core.Session) {
	t := a.attach(item, prev.owner)
	if t == nil {
		return
	}
	if prev.owner.current == prev {
		prev.owner.current = t
	}
	if a.active.Peek() == prev {
		a.active.Set(t)
	}
	if a.active.Peek() == t.owner.current {
		a.redrawPanes()
	}
	prev.term.Close()
}

func (a *app) attach(item core.Session, group *tab) *terminalPane {
	item.ReportedDir = ""
	t := &terminalPane{Session: item, owner: group}
	update := func(fn func()) {
		a.post(func() {
			if a.ctx.Err() != nil || a.find(t.Address) != t || t.disconnected {
				return
			}
			fn()
			a.changed()
		})
	}
	conn := a.client.NewStream(a.ctx, item.Address, core.AttachOptions{
		History: a.history, Background: background, Foreground: foreground,
		CanRepaint: func() bool {
			v := t.term.Viewport()
			return !v.Alt && v.AtBottom && v.Total-v.Rows <= a.history
		},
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
		OnZoom: func(z terminal.Zoom) bool {
			if z.Reset {
				resetZoom()
			} else {
				zoomWindow(z.Steps)
			}
			return true
		},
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
				a.requestRefresh()
			})
		},
	})
	if err != nil {
		conn.Close()
		a.actionErr = err.Error()
		a.changed()
		return nil
	}
	t.term = term
	a.panes[item.Address] = t
	return t
}

func (a *app) layoutFor(group *tab) core.SpaceTab {
	id := group.current.ID()
	var match core.SpaceTab
	for _, space := range a.inventory.Spaces[group.current.Host()] {
		for _, spec := range space.Tabs {
			if len(spec.Terminals) == 0 {
				continue
			}
			if group.layout.ID != "" && spec.ID == group.layout.ID {
				return spec
			}
			if slices.Contains(spec.Terminals, id) {
				match = spec
			}
		}
	}
	if len(match.Terminals) > 0 {
		return match
	}
	var root core.Pane
	root.Content.Terminal = id
	return core.SpaceTab{Root: root, Terminals: []string{id}}
}

func paneAddress(host, id string) string {
	if host == "" {
		return id
	}
	return host + "/" + id
}

func (a *app) forgetFinished() {
	if len(a.finished) == 0 || a.creating {
		return
	}
	referenced := make(map[string]bool)
	for host, spaces := range a.inventory.Spaces {
		for _, space := range spaces {
			for _, id := range space.Terminals {
				address := paneAddress(host, id)
				if a.finished[address] {
					referenced[address] = true
				}
			}
		}
	}
	a.finished = referenced
}

func (a *app) syncTabs() {
	if len(a.tabs) == 0 {
		return
	}
	live := make(map[string]core.Session, len(a.inventory.Terminals))
	for _, item := range a.inventory.Terminals {
		live[item.Address] = item
	}
	active := a.active.Peek()
	used := make(map[string]bool)
	kept := a.tabs[:0]
	var next *terminalPane
	fallback := 0
	for _, group := range a.tabs {
		host := group.current.Host()
		spec := a.withoutFinished(host, a.layoutFor(group))
		if group.current == active {
			fallback = len(kept)
		}
		old := group.current
		var first, selected *terminalPane
		changed := !reflect.DeepEqual(group.layout.Root, spec.Root)
		for _, id := range spec.Terminals {
			addr := paneAddress(host, id)
			if used[addr] {
				continue
			}
			p := a.find(addr)
			if item, ok := live[addr]; p == nil && ok && !a.unavailable[host] {
				p = a.attach(item, group)
				changed = true
			}
			if p == nil {
				continue
			}
			used[addr] = true
			p.owner = group
			if first == nil {
				first = p
			}
			if p == active || p == old && selected == nil {
				selected = p
			}
		}
		if first == nil {
			continue
		}
		if selected == nil {
			selected = first
		}
		group.layout, group.current = spec, selected
		kept = append(kept, group)
		if old == active || selected == active {
			next = selected
			if changed {
				a.redrawPanes()
			}
		}
	}
	clear(a.tabs[len(kept):])
	a.tabs = kept
	for addr, p := range a.panes {
		if !used[addr] {
			delete(a.panes, addr)
			p.term.Close()
		}
	}
	if active != nil && !used[active.Address] {
		if next == nil && len(kept) > 0 {
			next = kept[min(fallback, len(kept)-1)].current
		}
		a.activate(next)
	}
}

func (a *app) closeTab(t *terminalPane) {
	if t == nil {
		return
	}
	i := slices.Index(a.tabs, t.owner)
	if i < 0 {
		return
	}
	a.tabs = slices.Delete(a.tabs, i, i+1)
	if t.owner.current == a.active.Peek() {
		var next *terminalPane
		if len(a.tabs) > 0 {
			next = a.tabs[min(i, len(a.tabs)-1)].current
		}
		a.activate(next)
	}
	for address, p := range a.panes {
		if p.owner == t.owner {
			delete(a.panes, address)
			p.term.Close()
		}
	}
	a.changed()
}

func (a *app) cycle(delta int) {
	n := len(a.tabs)
	if n == 0 {
		return
	}
	i := slices.Index(a.tabs, a.active.Peek().owner)
	a.activate(a.tabs[(i+delta+n)%n].current)
}
