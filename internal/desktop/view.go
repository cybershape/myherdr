package desktop

import (
	"path/filepath"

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
	return "本机"
}

func (a *app) currentHost() string {
	if t := a.active.Peek(); t != nil {
		return t.Host()
	}
	return ""
}

func action(text, label string, fn func()) {
	ui.Row().Style(s.Width(28), s.Height(28), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), clickable).Label(label).Tooltip(label).Role(ui.RoleButton).OnClick(fn).Children(func() {
		ui.Text(text).Style(s.FontSize(18), s.TextColor(muted))
	})
}

func resetZoom() {
	ui.Current().SetZoom(1)
}

func zoomWindow(steps int) {
	c := ui.Current()
	percent := int(c.Zoom()*100+0.5) + 10*steps
	c.SetZoom(float32(min(200, max(70, percent))) / 100)
}

func zoomShortcuts() {
	zoomIn := func() { zoomWindow(1) }
	ui.Shortcut(ui.Cmd, ui.KeyEqual, zoomIn)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, zoomIn)
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { zoomWindow(-1) })
	ui.Shortcut(ui.Cmd, ui.Key0, resetZoom)
}

func (a *app) view() {
	a.post = ui.Current().Post
	zoomShortcuts()
	a.sidebarShortcuts()
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.showSettings)
	ui.Shortcut(ui.Cmd, ui.KeyT, func() { a.create(a.currentHost()) })
	ui.Shortcut(ui.Cmd, ui.KeyW, func() { a.closeTab(a.active.Peek()) })
	ui.Shortcut(ui.Cmd, ui.KeyR, a.refresh)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyBracketLeft, func() { a.cycle(-1) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyBracketRight, func() { a.cycle(1) })
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex(background)), s.TextColor(s.Hex(foreground)), a.uiFont(), s.Align(s.Stretch)).Children(func() {
		ui.Dynamic(func() {
			if !a.sidebarHidden.Get() {
				ui.Column().Style(s.Width(340), s.MaxWidth(s.Percent(55)), s.NoShrink(true), s.Background(chrome), s.Overflow(s.Clip)).Children(a.sidebar)
			} else {
				a.sidebarLayout().sidebarList()
			}
		})
		ui.Column().Style(expand, s.Overflow(s.Clip)).Children(func() {
			bar := ui.Current().TitleBar()
			ui.Row().DragWindow().Style(s.Height(titleBarHeight), s.NoShrink(true), s.Align(s.Center), s.Background(panel), s.Padding(0, 8), s.Gap(4)).Children(func() {
				ui.Dynamic(func() {
					if a.sidebarHidden.Get() {
						ui.Box().Style(s.Width(bar.Get().Left), s.NoShrink(true))
						a.sidebarLayout().iconButton("sidebar", "Show sidebar", a.toggleSidebar)
					}
				})
				ui.Row().Style(expand, s.Overflow(s.ScrollX), s.Height(s.Fill), s.Align(s.End), s.Gap(3)).Children(func() { ui.Dynamic(a.tabBar) })
				action("+", "在当前机器新建终端", func() { a.create(a.currentHost()) })
			})
			ui.Column().Style(expand, s.Padding(8, 10), s.Overflow(s.Clip)).Children(func() {
				ui.Dynamic(a.paneView)
			})
			ui.Row().Style(s.Height(32), s.NoShrink(true), s.Background(panel), s.Align(s.Center), s.Padding(0, 12), s.Gap(12), a.uiSize(-1), s.TextColor(muted)).Children(func() { ui.Dynamic(a.status) })
		})
	})
	ui.Dialog(a.settingsOpen, a.settingsDialog)
	ui.Dialog(a.spaceDialogOpen, a.spaceDialog)
}

func dot(color s.Color) {
	ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(color))
}

func (a *app) tabBar() {
	a.revision.Get()
	active := a.active.Get()
	for _, group := range a.tabs {
		t := group.current
		title := sessionLabel(t.Session)
		if group.layout.Name != "" {
			title = plainText(group.layout.Name)
		}
		bg := panel
		color := muted
		if active == t {
			bg = s.Hex(background)
			color = accent
		}
		color = stateColor(a.program(t.Session).State, color)
		if t.disconnected || t.notice != "" {
			color = warning
		}
		row := ui.Row().Style(s.Width(186), s.NoShrink(true), s.Height(38), s.Radius(7, 7, 0, 0), s.Padding(0, 4, 0, 10), s.Background(bg), s.Align(s.Center), s.Gap(4))
		row.Children(func() {
			ui.Row().Style(expand, s.Height(s.Fill), s.Align(s.Center), s.Gap(8), clickable).Label("切换 " + t.Address).Tooltip(a.details(t.Session)).Role(ui.RoleButton).OnClick(func() { a.activate(t) }).Children(func() {
				dot(color)
				ui.Text(title).Style(single, expand)
				ui.Text(t.Address).Style(single, s.MaxWidth(72), a.uiSize(-2), s.TextColor(color))
			})
			action("×", "关闭标签 "+t.Address, func() { a.closeTab(t) })
		})
		if t == active {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	}
}

func (a *app) empty() {
	ui.Column().Style(expand, s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
		ui.Text(">_").Style(s.FontSize(34), s.FontWeight(s.Bold), s.TextColor(accent))
		ui.Text("选择左侧会话打开终端").Style(a.uiSize(3), s.FontWeight(s.Medium))
		ui.Text("关闭标签后，会话仍在 Core 上运行").Style(s.TextColor(muted))
		ui.Row().Style(s.Padding(9, 16), s.Radius(7), s.Background(selected), clickable).Label("新建终端").Role(ui.RoleButton).OnClick(func() { a.create("") }).Children(func() { ui.Text("+  在" + a.hostName("") + "新建终端").Style(s.TextColor(accent)) })
	})
}

func (a *app) status() {
	a.revision.Get()
	t := a.active.Get()
	switch {
	case a.actionErr != "" || a.listErr != "":
		problem := a.actionErr
		if problem == "" {
			problem = a.listErr
		}
		ui.Text(problem).Style(single, expand, s.TextColor(warning)).Tooltip(problem)
		action("↻", "重新刷新", func() { a.actionErr = ""; a.refresh(); a.changed() })
	case a.creating:
		ui.Text("正在新建终端…")
	case t != nil && t.disconnected:
		ui.Text("会话已断开  "+t.problem).Style(single, expand, s.TextColor(warning)).Tooltip(t.problem)
		ui.Text("重新连接").Style(s.TextColor(accent), clickable).OnClick(func() { a.open(t.Session) })
	case t != nil:
		address := t.Address
		if t.Host() == "" {
			address = a.hostName("") + "/" + address
		}
		ui.Text(address).Style(single, s.MaxWidth(200), s.TextColor(accent)).Tooltip(address)
		if t.notice != "" {
			ui.Text(t.notice).Style(single, expand, s.TextColor(warning)).Tooltip(t.notice)
			action("×", "关闭通知", func() { t.notice = ""; a.changed() })
			return
		}
		if text := a.activity(t); text != "" {
			ui.Text(text).Style(single, s.MaxWidth(260), s.TextColor(stateColor(a.program(t.Session).State, muted))).Tooltip(a.details(t.Session))
		}
		ui.Text(plainText(t.Directory())).Style(single, expand).Tooltip(plainText(t.Directory()))
	default:
		ui.Text("herdr-core")
	}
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
