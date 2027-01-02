package desktop

import (
	"runtime"
	"time"

	"myherdr/internal/config"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var bindWindowButtons = func(*mygo.Window, *ui.Signal[bool]) {}

func Run(cfg config.Config) error {
	mygo.Theme.SetSource(mygo.ThemeSource(cfg.Theme))
	mygo.App.WhenReady(func() {
		a := newApp(cfg)
		a.playSound = playSound
		a.loadSidebar()
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "Terminal", Submenu: []*mygo.MenuItem{
				{Label: "New Terminal", Accelerator: "CmdOrCtrl+T", Click: func(*mygo.MenuItem, *mygo.Window) { a.create(a.currentHost()) }},
				{Label: "Split Right", Accelerator: "CmdOrCtrl+D", Click: func(*mygo.MenuItem, *mygo.Window) { a.splitPane("row") }},
				{Label: "Split Down", Accelerator: "CmdOrCtrl+Shift+D", Click: func(*mygo.MenuItem, *mygo.Window) { a.splitPane("column") }},
				{Label: "Close Tab", Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) { a.closeTab(a.active.Peek()) }},
				{Label: "Toggle Sidebar", Accelerator: "CmdOrCtrl+B", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleSidebar() }},
				{Label: "Refresh Sessions", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) { a.refresh() }},
				{Label: "Settings…", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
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
			w := mygo.CurrentWindow()
			bindWindowButtons(w, a.sidebarHidden)
			a.trackZoom(w)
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
