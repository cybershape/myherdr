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
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex(background)), s.TextColor(s.Hex(foreground)), a.uiFont(), s.Align(s.Stretch)).Children(func() {
		ui.Dynamic(func() {
			if !a.sidebarHidden.Get() {
				ui.Column().Style(s.Width(340), s.MaxWidth(s.Percent(55)), s.NoShrink(true), s.Background(chrome), s.Overflow(s.Clip)).Children(a.sidebar)
			} else {
				a.sidebarLayout().sidebarList()
			}
		})
		ui.Column().Style(expand, s.Overflow(s.Clip)).Children(func() {
			ui.Dynamic(func() {
				if a.sidebarHidden.Get() {
					left := ui.Current().TitleBar().Get().Left
					ui.Row().DragWindow().Style(s.Height(titleBarHeight), s.NoShrink(true), s.Align(s.Center), s.PaddingLeft(left+8)).Children(func() {
						a.sidebarLayout().iconButton("sidebar", "Show sidebar", a.toggleSidebar)
					})
				}
			})
			ui.Column().Style(expand, s.Padding(8, 10), s.Overflow(s.Clip)).Children(func() {
				ui.Dynamic(a.paneView)
			})
			ui.Dynamic(a.terminalAlert)
		})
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
		ui.Text("选择左侧会话打开终端").Style(a.uiSize(3), s.FontWeight(s.Medium))
		ui.Text("关闭标签后，会话仍在 Core 上运行").Style(s.TextColor(muted))
		ui.Row().Style(s.Padding(9, 16), s.Radius(7), s.Background(selected), clickable).Label("新建终端").Role(ui.RoleButton).OnClick(func() { a.create("") }).Children(func() { ui.Text("+  在" + a.hostName("") + "新建终端").Style(s.TextColor(accent)) })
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
		label = "重新刷新"
		handle = func() { a.actionErr = ""; a.refresh(); a.changed() }
	case t != nil && t.disconnected:
		message, label = "会话已断开  "+t.problem, "重新连接"
		handle = func() { a.open(t.Session) }
	case t != nil && t.notice != "":
		message, label = t.notice, "关闭通知"
		handle = func() { t.notice = ""; a.changed() }
	default:
		return
	}
	ui.Row().Style(s.Position(s.Absolute), s.Top(8), s.Right(10), s.MaxWidth(s.Percent(90)), s.Background(panel), s.Radius(6), s.Padding(6, 10), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(message).Style(single, s.TextColor(warning)).Tooltip(message)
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
