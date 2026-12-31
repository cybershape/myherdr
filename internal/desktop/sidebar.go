package desktop

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myherdr/internal/core"
)

const titleBarHeight = 56

type sidebarLayout struct {
	*app
	unit float32
}

func (a *app) sidebarLayout() sidebarLayout {
	return sidebarLayout{app: a, unit: max(9, a.fonts.Get().UISize) / 13}
}

var (
	chrome        = s.Hex("#1e1e1e")
	raised        = s.Hex("#303030")
	sideDim       = s.Hex("#b5b5b5")
	sideText      = s.Hex("#e8e8e8")
	sideLine      = s.Hex("#646464")
	sideBlue      = s.Hex("#2fafff")
	sideRed       = s.Hex("#ff6b55")
	sideHover     = s.Of(s.Cursor(s.CursorPointer), s.Hover(s.Background(raised)))
	machineColors = []string{"#00d3d0", "#d0bc00", "#2fafff", "#feacd0", "#44bc44", "#ff5f59", "#4ae2f0", "#fec43f", "#79a8ff", "#b6a0ff", "#70b900", "#ff6b55"}
	avatarColors  = []string{"#22a99a", "#e3814f", "#5b8def", "#8b7cf6", "#3fae6a", "#d9649a"}
)

func (a *app) sidebar() {
	ui.DynamicOn(a.sidebarLayout, sidebarLayout.render)
}

func (a sidebarLayout) render() {
	ui.Row().DragWindow().Style(s.Height(titleBarHeight), s.PaddingRight(10*a.unit), s.NoShrink(true), s.Align(s.Center), s.Gap(2*a.unit), s.Justify(s.End)).ContextMenu(func(m *ui.Menu) {
		m.Item("恢复隐藏的 Space").Disabled(len(a.side.Closed) == 0).OnClick(func() { clear(a.side.Closed); a.sideChanged() })
		m.Item("刷新会话").OnClick(a.refresh)
		m.Item("设置").OnClick(a.showSettings)
	}).Children(func() {
		ui.Dynamic(func() {
			a.revision.Get()
			name, label := "sleep-on", "Sleep guard active (waiting for working agents)"
			if a.side.GuardOff {
				name, label = "sleep-off", "Sleep guard disabled (click to enable)"
			} else if a.guardCancel != nil {
				label = fmt.Sprintf("Blocking sleep (%d agents working)", a.busy)
			}
			b := a.iconButton(name, label, func() { a.side.GuardOff = !a.side.GuardOff; a.updateGuard(); a.sideChanged() })
			if a.guardCancel != nil {
				b.Style(s.TextColor(sideBlue))
			}
		})
		a.iconButton("sidebar", "Hide sidebar (Cmd+B)", a.toggleSidebar)
	})
	ui.ScrollView().Style(expand).Children(func() {
		ui.Column().Style(s.Padding(0, 8*a.unit, 8*a.unit), s.TextColor(sideText)).Children(func() { ui.Dynamic(a.sidebarList) })
	})
}

type sideMachine struct {
	core.Machine
	spaces []*sideSpace
	away   bool
}

func (a sidebarLayout) sidebarList() {
	a.revision.Get()
	a.spaceOrder = nil
	a.agentOrder = nil
	a.rowOrder = nil
	active := ""
	if t := a.active.Get(); t != nil {
		active = t.Address
	}
	machines := slices.Clone(a.inventory.Machines)
	slices.SortFunc(machines, func(i, j core.Machine) int { return cmp.Compare(i.Name, j.Name) })
	var normal, away, idle []sideMachine
	state := "connected"
	if a.listErr != "" {
		state = "unreachable"
	} else if a.revision.Peek() == 0 {
		state = "connecting"
	}
	for _, m := range append([]core.Machine{{State: state}}, machines...) {
		if m.Temporary {
			continue
		}
		if m.Name != "" && !slices.Contains(a.side.Machines, m.Name) {
			a.side.Machines = append(a.side.Machines, m.Name)
		}
		roots, order := a.spaceTree(m.Name, len(a.spaceOrder))
		a.spaceOrder = append(a.spaceOrder, order...)
		for _, w := range roots {
			a.reveal(w, nil, active)
			for _, child := range w.children {
				a.reveal(child, w, active)
			}
		}
		group := sideMachine{m, roots, m.State == "unreachable" || a.unavailable[m.Name]}
		switch {
		case m.Name != "" && group.away:
			away = append(away, group)
		case m.Name != "" && len(order) == 0:
			idle = append(idle, group)
		default:
			normal = append(normal, group)
		}
	}
	a.assignColors()
	headers := len(normal)+len(away)+len(idle) > 1
	a.indexRows(normal, headers)
	if !a.side.Folded["away"] {
		a.indexRows(away, true)
	}
	if !a.side.Folded["idle"] {
		a.indexRows(idle, true)
	}
	if a.sidebarHidden.Get() {
		return
	}
	for _, m := range normal {
		a.machine(m, active, headers)
	}
	a.section("away", "Unreachable machines", "server-off", away, active)
	a.section("idle", "Idle machines", "clock", idle, active)
}

func (a *app) indexRows(machines []sideMachine, headers bool) {
	var addRow func(*sideTab)
	addRow = func(row *sideTab) {
		a.rowOrder = append(a.rowOrder, row)
		for _, child := range a.visibleChildren(row) {
			addRow(child)
		}
	}
	var visit func(*sideSpace)
	visit = func(w *sideSpace) {
		if a.side.Folded["space/"+w.key.String()] {
			return
		}
		for _, t := range w.rows {
			addRow(t)
			if t.agents == 1 {
				a.agentOrder = append(a.agentOrder, t.lead)
				t.index = len(a.agentOrder)
			}
		}
		if !a.side.Folded["repo/"+w.key.host+"/"+w.repo.Common] {
			for _, child := range w.children {
				visit(child)
			}
		}
	}
	for _, m := range machines {
		if headers && a.side.Folded["machine/"+m.Name] {
			continue
		}
		for _, w := range m.spaces {
			visit(w)
		}
	}
}

func (a *app) assignColors() {
	counts := make([]int, len(avatarColors))
	for _, w := range a.spaceOrder {
		if i, ok := a.side.Colors[w.key.String()]; ok && i >= 0 && i < len(counts) {
			counts[i]++
		}
	}
	for _, w := range a.spaceOrder {
		if w.name == "~" {
			delete(a.side.Colors, w.key.String())
			continue
		}
		if i, ok := a.side.Colors[w.key.String()]; ok && i >= 0 && i < len(counts) {
			continue
		}
		i := slices.Index(counts, slices.Min(counts))
		counts[i]++
		a.side.Colors[w.key.String()] = i
	}
}

func arrow(folded bool) string {
	if folded {
		return "chevron-right"
	}
	return "chevron-down"
}
func (a sidebarLayout) rule(color s.Color, alpha float32) {
	ui.Box().Style(expand, s.MinWidth(8*a.unit), s.Height(1), s.Background(color), s.Opacity(alpha))
}
func (a sidebarLayout) sidebarHeader() ui.Element {
	return ui.Row().Style(s.Height(22*a.unit), s.Padding(0, 10*a.unit, 0, 8*a.unit), s.Gap(4*a.unit), s.Align(s.Center), s.TextColor(sideDim), s.FontWeight(s.Medium), s.NoShrink(true), s.Cursor(s.CursorPointer)).Role(ui.RoleButton)
}
func (a sidebarLayout) section(key, title, glyph string, items []sideMachine, active string) {
	if len(items) == 0 {
		return
	}
	bg, color := raised, sideDim
	if key == "away" {
		bg, color = s.Hex("#402a26"), sideRed
	}
	folded := a.side.Folded[key]
	ui.Column().Style(s.Background(bg), s.MarginTop(4*a.unit), s.Radius(6*a.unit), s.NoShrink(true)).Children(func() {
		head := a.sidebarHeader().Style(s.MarginTop(4 * a.unit)).Label(title).OnClick(func() { a.fold(key) })
		if !folded {
			head.Style(s.MarginBottom(4 * a.unit))
		}
		head.Children(func() {
			a.sideIcon(glyph, 14).Style(s.TextColor(color))
			ui.Text(strings.ToUpper(title)).Style(single, s.MaxWidth(224))
			a.rule(sideLine, 1)
			ui.Text(fmt.Sprint(len(items)))
			a.sideIcon(arrow(folded), 12)
		})
		if !folded {
			for _, m := range items {
				a.machine(m, active, true)
			}
		}
	})
}
func (a sidebarLayout) machine(m sideMachine, active string, header bool) {
	key := "machine/" + m.Name
	folded := header && a.side.Folded[key]
	name, glyph := m.Name, "server"
	if name == "" {
		name, glyph = "This computer", "monitor"
		if a.client.SSH != "" {
			name, glyph = a.client.SSH, "server"
		}
	}
	color := s.Hex(machineColors[(1+slices.Index(a.side.Machines, m.Name))%len(machineColors)])
	connected := m.State == "connected" && !m.away
	add := func() { a.newSpace(m.Name, "") }
	if header {
		a.sidebarHeader().Label(name).Tooltip(m.Why).OnClick(func() { a.fold(key) }).Children(func() {
			a.sideIcon(glyph, 14).Style(s.TextColor(color))
			ui.Text(name).Style(single, s.MaxWidth(224), s.TextColor(color))
			a.rule(color, 0.5)
			if connected {
				a.sideIcon("plus", 12).Style(sideHover).Label("New space here " + name).Tooltip("New space here").Role(ui.RoleButton).OnClick(add)
			} else if m.away {
				dot(sideRed)
			} else {
				ui.Text(strings.ReplaceAll(m.State, "_", " "))
				dot(sideDim)
			}
			a.sideIcon(arrow(folded), 12)
		})
	}
	if folded {
		return
	}
	if len(m.spaces) == 0 || m.spaces[0].key.id == "" {
		if connected || m.State == "connecting" {
			row := a.treeRow(0, spaceHeight).Style(s.TextColor(sideDim))
			if connected {
				row.Style(sideHover).Role(ui.RoleButton).Label("New space there " + name).OnClick(add).Children(func() { a.sideIcon("plus", 12); ui.Text("New space there") })
			} else {
				row.Children(func() { ui.Text("Loading…") })
			}
		}
	}
	for _, w := range m.spaces {
		a.spaceRow(w, active, "", m.away)
	}
}
