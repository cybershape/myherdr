package desktop

import (
	"runtime"
	"time"

	"myherdr/internal/config"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func Run(cfg config.Config) error {
	mygo.Theme.SetSource(mygo.ThemeSource(cfg.Theme))
	mygo.App.WhenReady(func() {
		a := newApp(cfg)
		a.loadSidebar()
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "终端", Submenu: []*mygo.MenuItem{
				{Label: "新建终端", Accelerator: "CmdOrCtrl+T", Click: func(*mygo.MenuItem, *mygo.Window) { a.create(a.currentHost()) }},
				{Label: "向右分屏", Accelerator: "CmdOrCtrl+D", Click: func(*mygo.MenuItem, *mygo.Window) { a.splitPane("row") }},
				{Label: "向下分屏", Accelerator: "CmdOrCtrl+Shift+D", Click: func(*mygo.MenuItem, *mygo.Window) { a.splitPane("column") }},
				{Label: "关闭标签", Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) { a.closeTab(a.active.Peek()) }},
				{Label: "刷新会话", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) { a.refresh() }},
				{Label: "设置…", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
			}},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		opts := mygo.WindowOptions{Title: "MyHerdr", Width: 1180, Height: 760, MinWidth: 650, MinHeight: 400, Content: ui.View(func() {
			ui.Watch(a.theme.Get, func(source, _ mygo.ThemeSource) {
				if source != mygo.Theme.Source() {
					mygo.Theme.SetSource(source)
				}
			})
			a.view()
			a.refresh()
			go a.refreshPeriodically(cfg.RefreshSeconds)
		})}
		if runtime.GOOS == "darwin" {
			opts.TitleBarStyle = mygo.TitleBarHidden
			opts.TrafficLightPosition = &mygo.Point{X: 16, Y: 21}
		}
		w := mygo.NewWindow(opts)
		if runtime.GOOS == "darwin" {
			updateRadius := func() { a.windowRadius.Set(float32(w.CornerRadius())) }
			updateRadius()
			w.OnEnterFullScreen(updateRadius)
			w.OnLeaveFullScreen(updateRadius)
		}
		a.windowActive = w.IsFocused()
		w.OnFocus(func() { a.setWindowActive(true) })
		w.OnBlur(func() { a.setWindowActive(false) })
		w.OnClosed(func() { a.shutdown(); mygo.App.Quit() })
	})
	return mygo.App.Run()
}

func (a *app) refreshPeriodically(seconds int) {
	timer := time.NewTicker(time.Duration(seconds) * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-timer.C:
			a.post(a.refresh)
		}
	}
}
