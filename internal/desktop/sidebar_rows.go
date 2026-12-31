package desktop

import (
	"embed"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myherdr/internal/core"
)

//go:embed icons/*.svg
var iconFiles embed.FS
var iconCache sync.Map

func iconSVG(name string) *ui.SVG {
	if icon, ok := iconCache.Load(name); ok {
		return icon.(*ui.SVG)
	}
	b, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		return nil
	}
	icon, err := ui.ParseSVG(b)
	if err != nil {
		return nil
	}
	iconCache.Store(name, icon)
	return icon
}
func (a sidebarLayout) sideIcon(name string, size float32) ui.Element {
	icon := iconSVG(name)
	if icon == nil {
		icon = iconSVG("program")
	}
	return ui.Icon(icon).Style(s.Width(size*a.unit), s.Height(size*a.unit), s.NoShrink(true))
}
func (a sidebarLayout) iconButton(name, label string, fn func()) ui.Element {
	return ui.Row().Style(s.Width(26*a.unit), s.Height(26*a.unit), s.Align(s.Center), s.Justify(s.Center), s.Radius(6*a.unit), s.TextColor(sideDim), sideHover).Label(label).Tooltip(label).Role(ui.RoleButton).OnClick(fn).Children(func() { a.sideIcon(name, 14) })
}
func programIcon(p core.Session) string {
	name := strings.ToLower(programName(p))
	switch name {
	case "zsh", "bash", "fish", "sh", "nu", "pwsh", "shell", "terminal", "dash", "powershell", "cmd", "elvish", "xonsh", "tcsh", "csh", "ksh", "ion":
		return "shell"
	case "claude code", "claude-code":
		return "claude"
	case "mosh", "et":
		return "ssh"
	case "python3":
		return "python"
	case "openai codex":
		return "codex"
	}
	if iconSVG(name) != nil {
		return name
	}
	if p.Status.State != "" {
		return "agent"
	}
	return "program"
}

const (
	spaceHeight = 30
	tabHeight   = 26
	rowGap      = 4
	rowPadding  = 8
	treeIndent  = 20
	avatarSize  = 18
)

func (a sidebarLayout) treeRow(depth int, height float32) ui.Element {
	return ui.Row().Style(s.Height(height*a.unit), s.MarginBottom(rowGap*a.unit),
		s.Padding(0, rowPadding*a.unit, 0, (rowPadding+treeIndent*float32(depth))*a.unit),
		s.Gap(8*a.unit), s.Radius(8*a.unit), s.Align(s.Center), s.NoShrink(true))
}

func (a sidebarLayout) treeLines(lines string, height float32) {
	for i, c := range lines {
		left := (rowPadding + (avatarSize-1.5)/2 + treeIndent*float32(i)) * a.unit
		if c == '|' || c == '+' {
			ui.Box().Style(s.Position(s.Absolute), s.Left(left), s.Top(-rowGap/2*a.unit), s.Height((height+rowGap)*a.unit), s.Width(1.5*a.unit), s.Background(sideLine))
		}
		if c == '+' || c == 'L' {
			ui.Box().Style(s.Position(s.Absolute), s.Left(left), s.Top(-rowGap*a.unit), s.Width((treeIndent-avatarSize/2-1.25)*a.unit), s.Height((height/2+rowGap)*a.unit), s.BorderWidth(0, 0, 1.5*a.unit, 1.5*a.unit), s.Radius(0, 0, 0, 6*a.unit), s.BorderColor(sideLine))
		}
	}
}
func turn(last bool) string {
	if last {
		return "L"
	}
	return "+"
}
func under(lines string) string { return strings.NewReplacer("+", "|", "L", " ").Replace(lines) }
func (a sidebarLayout) centerIcon(size float32) ui.Element {
	return ui.Row().Style(s.Width(size*a.unit), s.Height(size*a.unit), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
}
func (a sidebarLayout) badge(index int, mod string, size float32) {
	a.centerIcon(size).Style(s.Background(sideBlue), s.Radius(4*a.unit), s.TextColor(badgeText), s.FontWeight(s.Bold)).Label(fmt.Sprintf("%s+%d", mod, index)).Children(func() { ui.Text(fmt.Sprint(index)) })
}
func (a sidebarLayout) spaceRow(w *sideSpace, active, branch string, away bool) {
	key := "space/" + w.key.String()
	folded := a.side.Folded[key]
	repoKey := "repo/" + w.key.host + "/" + w.repo.Common
	if w.key.id != "" {
		label := a.hostName(w.key.host) + " / " + w.name
		row := a.treeRow(len(branch), spaceHeight).Style(sideHover).Label(label).Tooltip(w.folder).Role(ui.RoleButton)
		row.OnClick(func() { a.selectSpace(w) }).ContextMenu(func(m *ui.Menu) { a.spaceMenu(m, w, away) })
		over := ui.NewSignal(0)
		row.Drag(w.key).OnDragOver(func(k spaceKey, on bool) {
			v := 0
			if on && k.host == w.key.host && k != w.key {
				for _, src := range a.spaceOrder {
					if src.key == k {
						v = 1
						if src.index < w.index {
							v = 2
						}
					}
				}
			}
			over.Set(v)
		}).OnDrop(func(src spaceKey, _ ui.Point) { a.moveSpace(src, w.key) })
		row.Children(func() {
			a.treeLines(branch, spaceHeight)
			ui.Dynamic(func() {
				if n := over.Get(); n != 0 {
					line := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(2*a.unit), s.Background(sideBlue))
					if n == 1 {
						line.Style(s.Top(0))
					} else {
						line.Style(s.Bottom(0))
					}
				}
			})
			avatar := a.centerIcon(avatarSize)
			hot := ui.NewSignal(false)
			if w.count > 0 {
				avatar.Label("Fold " + label).Role(ui.RoleButton).OnClick(func() { a.fold(key) }).OnHover(hot.Set)
			}
			avatar.Children(func() {
				ui.Dynamic(func() {
					if ui.Current().Modifiers()&ui.Ctrl != 0 && w.index <= 9 {
						a.badge(w.index, "ctrl", avatarSize)
					} else if branch != "" {
						a.sideIcon("branch", 16).Style(s.TextColor(sideDim))
					} else {
						r, _ := utf8.DecodeRuneInString(w.name)
						color := a.side.Colors[w.key.String()]
						a.centerIcon(avatarSize).Style(s.Background(s.Hex(avatarColors[color])), s.Radius(5*a.unit), s.TextColor(s.Hex("#ffffff"))).Children(func() { ui.Text(strings.ToUpper(string(r))) })
					}
					if folded || hot.Get() {
						a.centerIcon(10).Style(s.Position(s.Absolute), s.Right(-3*a.unit), s.Bottom(-3*a.unit), s.Radius(5*a.unit), s.Background(chrome)).Children(func() { a.sideIcon(arrow(folded), 8) })
					}
				})
			})
			ui.Text(w.name).Style(single, s.MaxWidth(210))
			a.gitTail(w, branch != "")
			if len(w.children) > 0 {
				hide := a.side.Folded[repoKey]
				ui.Row().Style(s.Align(s.Center), s.Gap(3*a.unit), s.Padding(0, 4*a.unit), s.TextColor(sideDim)).Role(ui.RoleButton).Label("Worktrees " + w.name).OnClick(func() { a.fold(repoKey) }).Children(func() {
					a.sideIcon(arrow(hide), 11)
					if hide {
						ui.Text(fmt.Sprint(len(w.children)))
					}
				})
			}
			if w.count > 0 {
				c := sideDim
				if folded {
					c = sideText
				}
				ui.Text(fmt.Sprint(w.count)).Style(s.NoShrink(true), s.TextColor(c))
			}
		})
	}
	if folded {
		return
	}
	for i, t := range w.rows {
		a.tabRow(t, active, under(branch)+turn(i == len(w.rows)-1), false)
	}
	if !a.side.Folded[repoKey] {
		for i, child := range w.children {
			a.spaceRow(child, active, turn(i == len(w.children)-1), away)
		}
	}
}
func (a sidebarLayout) gitTail(w *sideSpace, nested bool) {
	r := w.repo
	ui.Row().Style(expand, s.Justify(s.End), s.Align(s.Center), s.TextColor(sideDim), s.Gap(4*a.unit)).Children(func() {
		var names []string
		if !nested && r.Name != "" && !strings.EqualFold(w.name, r.Name) {
			names = append(names, r.Name)
		}
		if r.Branch != "" && r.Branch != "main" && r.Branch != "master" && !strings.EqualFold(w.name, r.Branch) {
			names = append(names, r.Branch)
		}
		if len(names) > 0 {
			ui.Text(strings.Join(names, " · ")).Style(single)
		}
		if r.Ahead > 0 {
			ui.Text(fmt.Sprintf("↑%d", r.Ahead)).Style(s.TextColor(sideGreen), s.NoShrink(true))
		}
		if r.Behind > 0 {
			ui.Text(fmt.Sprintf("↓%d", r.Behind)).Style(s.TextColor(sideRed), s.NoShrink(true))
		}
	})
}
func age(since time.Time) string {
	d := time.Since(since)
	switch {
	case d < time.Minute:
		return "<1m"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
func (a sidebarLayout) statusMark(state string) {
	if state == "" {
		return
	}
	a.centerIcon(16).Label(state).Role(ui.RoleStatus).Children(func() {
		switch state {
		case "working":
			ui.Spinner().Style(s.Width(12*a.unit), s.Height(12*a.unit), s.TextColor(sideBlue))
		case "blocked":
			a.centerIcon(14).Style(s.Background(s.Hex("#ff6b5526")), s.Radius(4*a.unit), s.TextColor(sideRed), s.FontWeight(s.Bold)).Children(func() { ui.Text("!") })
		case "done":
			a.centerIcon(7).Style(s.Radius(4*a.unit), s.Background(sideGreen))
		default:
			a.centerIcon(7).Style(s.Radius(4*a.unit), s.BorderWidth(1.5*a.unit), s.BorderColor(s.Hex("#989898")))
		}
	})
}
func blockedChildren(rows []*sideTab) (out []*sideTab) {
	for _, t := range rows {
		if t.lead.Status.State == "error" || t.lead.Status.State == "blocked" {
			only := *t
			only.children = nil
			out = append(out, &only)
		}
		out = append(out, blockedChildren(t.children)...)
	}
	return
}
func (a *app) visibleChildren(t *sideTab) []*sideTab {
	if a.side.Folded["agent/"+t.lead.Address] {
		return blockedChildren(t.children)
	}
	return t.children
}

func (a sidebarLayout) tabRow(t *sideTab, active, lines string, child bool) {
	p := t.lead
	on := t.contains(active)
	index := t.index
	key := "agent/" + p.Address
	folded := a.side.Folded[key]
	color := sideText
	if !on && (child || t.agents != 1 || t.state == "idle") {
		color = sideIdle
	}
	row := a.treeRow(len(lines), tabHeight).Style(s.Cursor(s.CursorPointer)).Label(p.Address).Role(ui.RoleButton).OnClick(func() { a.openRow(t) })
	details := a.details(p)
	ui.TooltipBase(row, details, func(tip ui.Element) {
		tip.Style(a.uiFont(), s.MaxWidth(360*a.unit), s.Padding(8*a.unit, 10*a.unit), s.Radius(6*a.unit),
			s.Background(s.Palette.Inverse), s.TextColor(s.Palette.InverseText),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}))
		ui.Text(details)
	})
	if len(t.panes) > 1 {
		row.ContextMenu(func(m *ui.Menu) {
			for _, pane := range t.panes {
				m.Item(programName(pane) + " · " + pane.ID()).OnClick(func() { a.open(pane) })
			}
		})
	}
	if t.state == "blocked" || t.state == "done" {
		tint := "#ff5f59"
		if t.state == "done" {
			tint = "#44bc44"
		}
		if on {
			row.Style(s.Background(s.Hex(tint + "38")))
		} else {
			row.Style(s.Background(s.Hex(tint+"1f")), s.Hover(s.Background(s.Hex(tint+"2e"))))
		}
	} else if on {
		row.Style(s.Background(sideActive))
	} else {
		row.Style(sideHover)
	}
	row.Children(func() {
		a.treeLines(lines, tabHeight)
		if index > 0 && index <= 9 {
			ui.Dynamic(func() {
				if a.showNumbers.Get() || ui.Current().Modifiers()&ui.Alt != 0 {
					a.badge(index, "alt", 16)
				}
			})
		}
		icon := a.centerIcon(avatarSize)
		if len(t.children) > 0 {
			icon.Role(ui.RoleButton).Label("Sub-agents " + p.Address).OnClick(func() { a.fold(key) })
		}
		size := float32(16)
		if child {
			size = 14
		}
		icon.Children(func() {
			name := programIcon(p)
			switch name {
			case "codex", "claude", "gemini":
				ui.Image(iconSVG(name)).Style(s.Width(size*a.unit), s.Height(size*a.unit), s.NoShrink(true))
			default:
				a.sideIcon(name, size).Style(s.TextColor(sideText))
			}
		})
		ui.Text(t.title).Style(single, expand, s.TextColor(color))
		if t.agents > 1 {
			ui.Text(fmt.Sprint(t.agents)).Style(s.TextColor(sideDim))
		}
		ui.Row().Style(s.MarginLeft(-4*a.unit), s.Align(s.Center), s.Gap(4*a.unit), s.NoShrink(true), s.TextColor(sideDim)).Children(func() {
			if len(t.children) > 0 && folded {
				ui.Text(fmt.Sprint(t.count() - 1)).OnClick(func() { a.fold(key) })
			}
			if when := a.side.Times[p.Address].Since; index != 0 && !when.IsZero() {
				ui.Text(age(when))
			}
			a.statusMark(t.state)
		})
	})
	if on && a.scrollTarget == active {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		a.scrollTarget = ""
	}
	kids := a.visibleChildren(t)
	for i, k := range kids {
		a.tabRow(k, active, under(lines)+turn(i == len(kids)-1), true)
	}
}
