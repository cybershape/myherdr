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
func sideIcon(name string, size float32) ui.Element {
	icon := iconSVG(name)
	if icon == nil {
		icon = iconSVG("program")
	}
	return ui.Icon(icon).Style(s.Width(size*zoom), s.Height(size*zoom), s.NoShrink(true))
}
func iconButton(name, label string, fn func()) ui.Element {
	return ui.Row().Style(s.Width(26*zoom), s.Height(26*zoom), s.Align(s.Center), s.Justify(s.Center), s.Radius(6*zoom), s.TextColor(sideDim), sideHover).Label(label).Tooltip(label).Role(ui.RoleButton).OnClick(fn).Children(func() { sideIcon(name, 14) })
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
func treeLines(lines string, height float32) {
	for i, c := range lines {
		left := (16.25 + 20*float32(i)) * zoom
		if c == '|' || c == '+' {
			ui.Box().Style(s.Position(s.Absolute), s.Left(left), s.Top(-2*zoom), s.Height((height+4)*zoom), s.Width(1.5*zoom), s.Background(sideLine))
		}
		if c == '+' || c == 'L' {
			ui.Box().Style(s.Position(s.Absolute), s.Left(left), s.Top((height/2-19)*zoom), s.Width(9.75*zoom), s.Height(19*zoom), s.BorderWidth(0, 0, 1.5*zoom, 1.5*zoom), s.Radius(0, 0, 0, 6*zoom), s.BorderColor(sideLine))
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
func centerIcon(size float32) ui.Element {
	return ui.Row().Style(s.Width(size*zoom), s.Height(size*zoom), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
}
func badge(index int, mod string, size float32) {
	centerIcon(size).Style(s.Background(sideBlue), s.Radius(4*zoom), s.TextColor(s.Hex("#000000")), s.FontWeight(s.Bold)).Label(fmt.Sprintf("%s+%d", mod, index)).Children(func() { ui.Text(fmt.Sprint(index)) })
}
func (a *app) spaceRow(w *sideSpace, active, branch string, away bool) {
	key := "space/" + w.key.String()
	folded := a.side.Folded[key]
	repoKey := "repo/" + w.key.host + "/" + w.repo.Common
	if w.key.id != "" {
		label := a.hostName(w.key.host) + " / " + w.name
		row := ui.Row().Style(s.Height(30*zoom), s.MarginBottom(4*zoom), s.Padding(0, 8*zoom, 0, (8+20*float32(len(branch)))*zoom), s.Gap(8*zoom), s.Radius(8*zoom), s.Align(s.Center), s.NoShrink(true), sideHover).Label(label).Tooltip(w.folder).Role(ui.RoleButton)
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
			treeLines(branch, 30)
			ui.Dynamic(func() {
				if n := over.Get(); n != 0 {
					line := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(2*zoom), s.Background(sideBlue))
					if n == 1 {
						line.Style(s.Top(0))
					} else {
						line.Style(s.Bottom(0))
					}
				}
			})
			avatar := centerIcon(18)
			hot := ui.NewSignal(false)
			if w.count > 0 {
				avatar.Label("Fold " + label).Role(ui.RoleButton).OnClick(func() { a.fold(key) }).OnHover(hot.Set)
			}
			avatar.Children(func() {
				ui.Dynamic(func() {
					if ui.Current().Modifiers()&ui.Ctrl != 0 && w.index <= 9 {
						badge(w.index, "ctrl", 18)
					} else if branch != "" {
						sideIcon("branch", 16).Style(s.TextColor(sideDim))
					} else {
						r, _ := utf8.DecodeRuneInString(w.name)
						color := a.side.Colors[w.key.String()]
						centerIcon(18).Style(s.Background(s.Hex(avatarColors[color])), s.Radius(5*zoom), s.TextColor(s.Hex("#ffffff"))).Children(func() { ui.Text(strings.ToUpper(string(r))) })
					}
					if folded || hot.Get() {
						centerIcon(10).Style(s.Position(s.Absolute), s.Right(-3*zoom), s.Bottom(-3*zoom), s.Radius(5*zoom), s.Background(chrome)).Children(func() { sideIcon(arrow(folded), 8) })
					}
				})
			})
			ui.Text(w.name).Style(single, s.MaxWidth(150*zoom))
			gitTail(w, branch != "")
			if len(w.children) > 0 {
				hide := a.side.Folded[repoKey]
				ui.Row().Style(s.Align(s.Center), s.Gap(3*zoom), s.Padding(0, 4*zoom), s.TextColor(sideDim)).Role(ui.RoleButton).Label("Worktrees " + w.name).OnClick(func() { a.fold(repoKey) }).Children(func() {
					sideIcon(arrow(hide), 11)
					if hide {
						ui.Text(fmt.Sprint(len(w.children)))
					}
				})
			}
			if w.count > 0 {
				c := sideLine
				if folded {
					c = sideDim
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
func gitTail(w *sideSpace, nested bool) {
	r := w.repo
	ui.Row().Style(expand, s.Justify(s.End), s.Align(s.Center), s.TextColor(sideDim), s.Gap(4*zoom)).Children(func() {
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
			ui.Text(fmt.Sprintf("↑%d", r.Ahead)).Style(s.TextColor(s.Hex("#44bc44")), s.NoShrink(true))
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
func statusMark(state string) {
	if state == "" {
		return
	}
	centerIcon(16).Label(state).Role(ui.RoleStatus).Children(func() {
		switch state {
		case "working":
			ui.Spinner().Style(s.Width(12*zoom), s.Height(12*zoom), s.TextColor(sideBlue))
		case "blocked":
			centerIcon(14).Style(s.Background(s.Hex("#ff6b5526")), s.Radius(4*zoom), s.TextColor(sideRed), s.FontWeight(s.Bold)).Children(func() { ui.Text("!") })
		case "done":
			centerIcon(7).Style(s.Radius(4*zoom), s.Background(s.Hex("#44bc44")))
		default:
			centerIcon(7).Style(s.Radius(4*zoom), s.BorderWidth(1.5*zoom), s.BorderColor(s.Hex("#989898")))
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
func (a *app) tabRow(t *sideTab, active, lines string, child bool) {
	p := t.lead
	on := t.contains(active)
	index := t.index
	key := "agent/" + p.Address
	folded := a.side.Folded[key]
	color := sideText
	if !on && (child || t.agents != 1 || t.state == "idle") {
		color = s.Hex("#d0d0d0")
	}
	row := ui.Row().Style(s.Padding(0, 8*zoom, 0, (8+20*float32(len(lines)))*zoom), s.MarginBottom(4*zoom), s.Height(26*zoom), s.Radius(8*zoom), s.Align(s.Center), s.Gap(8*zoom), s.NoShrink(true), s.Cursor(s.CursorPointer)).Label(p.Address).Role(ui.RoleButton).Tooltip(a.details(p)).OnClick(func() {
		if opened := a.find(p.Address); opened != nil && len(t.panes) > 1 {
			a.open(opened.owner.current.Session)
			return
		}
		a.open(p)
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
		row.Style(s.Background(s.Hex("#535353")))
	} else {
		row.Style(sideHover)
	}
	row.Children(func() {
		treeLines(lines, 26)
		if index > 0 && index <= 9 {
			ui.Dynamic(func() {
				if a.showNumbers.Get() || ui.Current().Modifiers()&ui.Alt != 0 {
					badge(index, "alt", 16)
				}
			})
		}
		icon := centerIcon(18)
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
				ui.Image(iconSVG(name)).Style(s.Width(size*zoom), s.Height(size*zoom), s.NoShrink(true))
			default:
				sideIcon(name, size).Style(s.TextColor(sideText))
			}
		})
		ui.Text(t.title).Style(single, expand, s.TextColor(color))
		if t.agents > 1 {
			ui.Text(fmt.Sprint(t.agents)).Style(s.TextColor(sideDim))
		}
		ui.Row().Style(s.MarginLeft(-4*zoom), s.Align(s.Center), s.Gap(4*zoom), s.NoShrink(true), s.TextColor(sideDim)).Children(func() {
			if len(t.children) > 0 && folded {
				ui.Text(fmt.Sprint(t.count() - 1)).OnClick(func() { a.fold(key) })
			}
			if when := a.side.Times[p.Address].Since; index != 0 && !when.IsZero() {
				ui.Text(age(when))
			}
			statusMark(t.state)
		})
	})
	if on && a.scrollTarget == active {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		a.scrollTarget = ""
	}
	kids := t.children
	if folded {
		kids = blockedChildren(kids)
	}
	for i, k := range kids {
		a.tabRow(k, active, under(lines)+turn(i == len(kids)-1), true)
	}
}
