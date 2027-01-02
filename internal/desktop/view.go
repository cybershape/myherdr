package desktop

import (
	"path/filepath"
	"time"

	"myherdr/internal/core"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) hostName(host string) string {
	if host != "" {
		return host
	}
	if a.client.SSH != "" {
		return a.client.SSH
	}
	return "This computer"
}

func (a *app) currentHost() string {
	if t := a.active.Peek(); t != nil {
		return t.Host()
	}
	return ""
}

func (a *app) zoomShortcuts() {
	zoomIn := func() { a.updateZoom(1, false) }
	ui.Shortcut(ui.Cmd, ui.KeyEqual, zoomIn)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, zoomIn)
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { a.updateZoom(-1, false) })
	ui.Shortcut(ui.Cmd, ui.Key0, func() { a.updateZoom(0, true) })
}

const tooltipDelay = 100 * time.Millisecond

func tooltip[V ui.StringValue](anchor ui.Element, text V) ui.Element {
	tooltipBase(anchor, text, nil)
	return anchor
}

func tooltipBase[V ui.StringValue](anchor ui.Element, text V, render func(ui.Element)) {
	c := ui.Current()
	var position ui.Point
	var readyAt time.Time
	anchor.OnPointerMove(func(x, y float32) {
		point := ui.Point{X: x, Y: y}
		if point != position || readyAt.IsZero() {
			position = point
			readyAt = c.Now().Add(tooltipDelay)
		}
	})
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		if render != nil {
			render(tip)
		}
		delay := readyAt.Sub(c.Now())
		if delay <= 0 || anchor.FocusVisible() {
			return
		}
		tip.Hidden(true)
		var cancel func()
		var show func()
		show = func() {
			if remaining := readyAt.Sub(c.Now()); remaining > 0 {
				cancel = c.After(remaining, show)
				return
			}
			tip.Hidden(false)
		}
		cancel = c.After(delay, show)
		ui.OnCleanup(func() { cancel() })
	})
}

func (a *app) view() {
	c := ui.Current()
	a.post = c.Post
	light, dark := ui.LightTheme(), ui.DarkTheme()
	for _, theme := range []*ui.Theme{light, dark} {
		theme.TooltipDelay = tooltipDelay
		theme.TooltipWarm = -1
	}
	c.SetThemes(light, dark)
	ui.Effect(func() {
		fonts := a.fonts.Get()
		c.SetTooltipStyle(s.Of(s.Font(fonts.UIFamily), s.FontSize(max(9, fonts.UISize)), s.FontWeight(s.Weight(fonts.UIWeight))))
	})
	a.zoomShortcuts()
	a.sidebarShortcuts()
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.showSettings)
	ui.Shortcut(ui.Cmd, ui.KeyT, func() { a.create(a.currentHost()) })
	ui.Shortcut(ui.Cmd, ui.KeyD, func() { a.splitPane("row") })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyD, func() { a.splitPane("column") })
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, func() { a.cyclePane(-1) })
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, func() { a.cyclePane(1) })
	ui.Shortcut(ui.Cmd, ui.KeyW, func() { a.closeTab(a.active.Peek()) })
	ui.Shortcut(ui.Cmd, ui.KeyR, a.refresh)
	width := ui.NewSignal(a.side.Width)
	split := ui.Split(width, func() {
		ui.Column().Style(expand, s.Background(chrome), s.Overflow(s.Clip)).Children(a.sidebar)
	}, func() {
		ui.Column().Style(expand, s.Overflow(s.Clip)).Children(func() {
			ui.Column().Style(expand, s.Background(a.terminalBackground), s.Padding(4), s.Overflow(s.Clip)).Children(func() {
				ui.Dynamic(a.paneView)
			})
			ui.Dynamic(a.terminalAlert)
		})
	})
	split.Collapsed(a.sidebarHidden).Gap(0).Handle(10).Reset(defaultSidebarWidth).Label("Sidebar width")
	split.LimitsFunc(func(room float32) ui.SplitLimits {
		limit := room * 0.55
		return ui.SplitLimits{FirstMin: min(200, limit), FirstMax: limit}
	})
	split.Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(background), s.TextColor(foreground), a.uiFont())
	var cancelSave func()
	split.OnChange(func() {
		a.side.Width = width.Peek()
		c := ui.Current()
		if p := a.active.Peek(); p != nil && !c.KeyDown(ui.KeyLeft) && !c.KeyDown(ui.KeyRight) {
			p.view.Focus()
		}
		if cancelSave != nil {
			cancelSave()
		}
		cancelSave = c.After(200*time.Millisecond, a.saveSidebar)
	})
	ui.OnCleanup(func() {
		if cancelSave != nil {
			cancelSave()
		}
	})
	ui.Dialog(a.settingsOpen, a.settingsDialog)
	ui.Dialog(a.spaceDialogOpen, a.spaceDialog)
}

func dot(color s.Color) {
	ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(color))
}

func (a *app) empty() {
	ui.Column().Style(expand, s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
		ui.Text(">_").Style(s.FontSize(34), s.FontWeight(s.Bold), s.TextColor(accent))
		ui.Text("Select a session to open a terminal").Style(a.uiSize(3), s.FontWeight(s.Medium))
		ui.Text("Sessions keep running in Core after you close a tab.").Style(s.TextColor(muted))
		ui.Row().Style(s.Padding(9, 16), s.Radius(7), s.Background(selected), clickable).Label("New Terminal").Role(ui.RoleButton).OnClick(func() { a.create("") }).Children(func() { ui.Text("+  New Terminal · " + a.hostName("")).Style(s.TextColor(accent)) })
	})
}

func (a *app) terminalAlert() {
	a.revision.Get()
	t := a.active.Get()
	var message, label string
	var handle func()
	switch {
	case a.actionErr != "" || a.listErr != "":
		message = a.actionErr
		if message == "" {
			message = a.listErr
		}
		label = "Retry"
		handle = func() { a.actionErr = ""; a.refresh(); a.changed() }
	case t != nil && t.disconnected:
		message, label = "Session disconnected · "+t.problem, "Reconnect"
		handle = func() { a.open(t.Session) }
	case t != nil && t.notice != "":
		message, label = t.notice, "Dismiss"
		handle = func() { t.notice = ""; a.changed() }
	default:
		return
	}
	ui.Row().Style(s.Position(s.Absolute), s.Top(8), s.Right(10), s.MaxWidth(s.Percent(90)), s.Background(panel), s.Radius(6), s.Padding(6, 10), s.Align(s.Center), s.Gap(8)).Children(func() {
		tooltip(ui.Text(message).Style(single, s.TextColor(warning)), message)
		ui.Text(label).Style(s.NoShrink(true), s.TextColor(accent), clickable).Role(ui.RoleButton).OnClick(handle)
	})
}

func sessionLabel(s core.Session) string {
	for _, text := range []string{s.Status.Title, s.Title, s.Name, s.Status.App, s.Foreground.Name} {
		if v := plainText(text); v != "" {
			return v
		}
	}
	if len(s.Argv) > 0 {
		return filepath.Base(s.Argv[0])
	}
	return s.Address
}
