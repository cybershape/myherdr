package desktop

import (
	"embed"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/loading"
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

func (a sidebarLayout) tailColumns(first, second func()) {
	ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(2*a.unit), s.TextColor(sideDim)).Children(func() {
		ui.Row().Style(s.MinWidth(36*a.unit), s.Align(s.Center), s.Justify(s.End)).Children(first)
		ui.Row().Style(s.Width(20*a.unit), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(second)
	})
}

func (a sidebarLayout) tailCell() ui.Element {
	return ui.Row().Style(s.MinWidth(12*a.unit), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
}

func (a sidebarLayout) gitCount(arrow string, count int, color s.Color) {
	if count <= 0 {
		return
	}
	value := fmt.Sprint(count)
	ui.Text(arrow).Style(s.TextColor(color))
	a.tailCell().Children(func() { ui.Text(value).Style(s.TextColor(color)).Label(arrow + value) })
}

func (a sidebarLayout) treeBody(lines string, content func()) {
	ui.Row().Style(expand, s.Overflow(s.Clip), s.Height(s.Fill), s.Align(s.Center), s.Gap(8*a.unit)).Children(func() {
		if len(lines) > 0 {
			ui.Box().Style(s.Width((treeIndent*float32(len(lines))-8)*a.unit), s.NoShrink(true))
		}
		content()
	})
}

func (a sidebarLayout) treeRow(height float32) ui.Element {
	return ui.Row().Style(s.Height(height*a.unit), s.MarginBottom(rowGap*a.unit),
		s.Padding(0, rowPadding*a.unit),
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
		row := a.treeRow(spaceHeight).Style(sideHover).Label(label).Tooltip(w.folder).Role(ui.RoleButton)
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
			a.treeBody(branch, func() {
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
			})
			a.tailColumns(func() {
				a.gitCount("↑", w.repo.Ahead, sideGreen)
				a.gitCount("↓", w.repo.Behind, sideRed)
			}, func() {
				if w.count > 0 {
					count := ui.Text(fmt.Sprint(w.count)).Style(single)
					if folded {
						count.Style(s.TextColor(sideText))
					}
				}
			})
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
	})
}
func age(since time.Time) (value, unit string) {
	d := time.Since(since)
	switch {
	case d < time.Minute:
		return "<1", "m"
	case d < time.Hour:
		return fmt.Sprint(int(d.Minutes())), "m"
	case d < 24*time.Hour:
		return fmt.Sprint(int(d.Hours())), "h"
	}
	return fmt.Sprint(int(d.Hours() / 24)), "d"
}

var (
	rippleExpand = ui.CubicBezier(0.165, 0.84, 0.44, 1)
	rippleFade   = ui.CubicBezier(0.3, 0.61, 0.355, 1)
)

func drawRipple(p *ui.Painter, r ui.Rect) {
	const period = 1800
	elapsed := int64(180)
	if !p.ReduceMotion() {
		elapsed = p.Now().UnixMilli() % period
		p.AnimationFrameRate(30)
	}
	scale := min(r.W, r.H) / 44
	for _, offset := range [...]int64{0, period / 2} {
		phase := float32((elapsed+offset)%period) / period
		radius := (1 + 19*rippleExpand(phase)) * scale
		var ring ui.Path
		ring.Circle(r.X+r.W/2, r.Y+r.H/2, radius)
		p.StrokePath(&ring, 2*scale, sideRed.Alpha(1-rippleFade(phase)))
	}
}

const loopCurve = "c -2 -2.7 -3.6 -4 -5.5 -4 a 4 4 0 0 0 0 8 c 1.9 0 3.5 -1.3 5.5 -4" +
	"s 3.6 -4 5.5 -4 a 4 4 0 0 1 0 8 c -1.9 0 -3.5 -1.3 -5.5 -4"

var loopTwoLaps = ui.MustParsePath("M0 0" + loopCurve + loopCurve)

func drawLoop(p *ui.Painter, r ui.Rect) {
	const period = 1600
	var phase float32
	if !p.ReduceMotion() {
		phase = float32(p.Now().UnixMilli()%period) / period
		p.AnimationFrameRate(30)
	}
	scale := min(r.W, r.H) * (44.0 / 43) / 24
	p.Transform(ui.Matrix{A: scale, D: scale, X: r.X + r.W/2, Y: r.Y + r.H/2}, func() {
		loop := *loopTwoLaps
		p.StrokePath(loop.Trim(0, 0.5), 2.5, sideBlue.Alpha(0.2))
		p.StrokePath(loop.Trim(phase/2, (phase+0.3)/2), 2.5, sideBlue)
	})
}

func (a sidebarLayout) statusMark(state string, spinner uint8) {
	var mark ui.Element
	switch state {
	case "":
		return
	case "working":
		opts := loading.Options{Size: 16 * a.unit, Color: sideBlue, FrameRate: 30}
		switch spinner {
		case spinnerLoop:
			mark = a.centerIcon(16).Draw(drawLoop)
		case spinnerBlocks:
			mark = loading.Blocks(opts)
		case spinnerEclipse:
			mark = loading.Eclipse(opts)
		case spinnerAtom:
			mark = loading.Atom(opts)
		case spinnerWave:
			mark = loading.Wave(opts)
		default:
			mark = loading.Comet(opts)
		}
	case "done":
		mark = loading.Pulse(loading.Options{Size: 16 * a.unit, Color: sideGreen, FrameRate: 30})
	case "blocked":
		mark = a.centerIcon(16).Draw(drawRipple)
	default:
		mark = a.centerIcon(16).Children(func() {
			a.centerIcon(7).Style(s.Radius(4*a.unit), s.BorderWidth(1.5*a.unit), s.BorderColor(s.Hex("#989898")))
		})
	}
	mark.Label(state).Role(ui.RoleStatus)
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
	row := a.treeRow(tabHeight).Style(s.Cursor(s.CursorPointer)).Label(p.Address).Role(ui.RoleButton).OnClick(func() { a.openRow(t) })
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
		a.treeBody(lines, func() {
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
			if len(t.children) > 0 && folded {
				ui.Text(fmt.Sprint(t.count() - 1)).Style(s.TextColor(sideDim)).OnClick(func() { a.fold(key) })
			}
		})
		if t.state != "" || t.agents > 1 {
			a.tailColumns(func() {
				when := a.side.Times[p.Address].Since
				if t.agents > 1 {
					a.tailCell().Children(func() { ui.Text(fmt.Sprint(t.agents)) })
				} else if index != 0 && !when.IsZero() {
					value, unit := age(when)
					ui.Text(value)
					a.tailCell().Children(func() { ui.Text(unit) })
				}
			}, func() { a.statusMark(t.state, t.spinner) })
		}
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
