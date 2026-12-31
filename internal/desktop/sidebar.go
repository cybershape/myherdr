package desktop

import (
	"fmt"

	"myherdr/internal/core"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) sidebar() {
	ui.Row().Style(s.Height(46), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(">_").Style(s.TextColor(accent), s.FontWeight(s.Bold), s.FontSize(17))
		ui.Text("MyHerdr").Style(expand, a.uiSize(2), s.FontWeight(s.Semibold))
		action("↻", "刷新会话", a.refresh)
	})
	ui.ScrollView().Style(expand).Children(func() {
		ui.Column().Style(s.Padding(4, 8), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				a.revision.Get()
				active := a.active.Get()
				state := "connected"
				if a.listErr != "" {
					state = "unreachable"
				} else if a.revision.Peek() == 0 {
					state = "connecting"
				}
				a.machine(core.Machine{State: state}, active)
				for _, m := range a.inventory.Machines {
					a.machine(m, active)
				}
			})
		})
	})
	ui.Row().Style(s.Padding(0, 10, 0, 16), s.Height(38), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(func() string {
			a.revision.Get()
			return fmt.Sprintf("%d 台机器    %d 个终端", 1+len(a.inventory.Machines), len(a.inventory.Terminals))
		}).Style(single, expand, s.TextColor(muted), a.uiSize(-1))
		ui.Row().Style(s.Padding(5, 8), s.Radius(6), s.NoShrink(true), clickable).Label("字体设置").Tooltip("字体设置").Role(ui.RoleButton).OnClick(a.showSettings).Children(func() {
			ui.Text("设置").Style(s.TextColor(accent))
		})
	})
}

func (a *app) machine(m core.Machine, active *tab) {
	folded := a.collapsed[m.Name]
	name := a.hostName(m.Name)
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
			ui.Row().Style(expand, s.Height(32), s.Radius(6), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), clickable).Label(name).Role(ui.RoleButton).OnClick(func() { a.collapsed[m.Name] = !folded; a.changed() }).Children(func() {
				if folded {
					ui.Text("›").Style(s.TextColor(muted))
				} else {
					ui.Text("⌄").Style(s.TextColor(muted))
				}
				if m.State == "connected" {
					dot(accent)
				} else {
					dot(warning)
				}
				ui.Text(name).Style(single, expand, s.FontWeight(s.Semibold)).Tooltip(name)
			})
			if m.State == "connected" {
				action("+", "在"+name+"新建终端", func() { a.create(m.Name) })
			}
		})
		if folded {
			return
		}
		groups := groupSpaces(m.Name, a.inventory)
		for _, group := range groups {
			a.spaceRow(group, active)
		}
		if len(groups) == 0 {
			text := "暂无终端"
			switch m.State {
			case "connecting":
				text = "正在连接…"
			case "needs_login":
				text = "需要登录"
			case "unreachable":
				text = "连接不可用"
			}
			ui.Text(text).Style(s.Padding(4, 24), s.TextColor(muted), a.uiSize(-1)).Tooltip(m.Why)
		}
	})
}

func (a *app) spaceRow(group spaceGroup, active *tab) {
	folded := a.foldedSpaces[group.key]
	arrow := "⌄"
	if folded {
		arrow = "›"
	}
	color := muted
	if active != nil {
		for _, item := range group.terminals {
			if item.Address == active.Address {
				color = accent
				break
			}
		}
	}
	var state string
	for _, item := range group.terminals {
		if st := a.program(item).State; priority(st) > priority(state) {
			state = st
		}
	}
	label := a.hostName(group.key.host) + " / " + group.name
	ui.Row().Style(s.Height(28), s.Padding(0, 10, 0, 22), s.Gap(7), s.Radius(6), s.Align(s.Center), clickable).
		Label(label).Tooltip(label).Role(ui.RoleButton).OnClick(func() {
		a.foldedSpaces[group.key] = !folded
		a.changed()
	}).Children(func() {
		ui.Text(arrow).Style(s.TextColor(color), s.Width(10))
		if state != "" {
			dot(stateColor(state, muted))
		}
		ui.Text(group.name).Style(single, expand, s.TextColor(color), s.FontWeight(s.Semibold))
		ui.Text(fmt.Sprint(len(group.terminals))).Style(a.uiSize(-2), s.TextColor(color), s.NoShrink(true))
	})
	if !folded {
		for _, item := range group.terminals {
			a.terminalRow(item, active)
		}
	}
}

func (a *app) terminalRow(item core.Session, active *tab) {
	id := item.ID()
	color := muted
	row := ui.Row().Style(s.Padding(7, 10, 7, 42), s.Radius(7), s.Align(s.Center), s.Gap(8), clickable).Label(item.Address).Role(ui.RoleButton).Tooltip(a.details(item)).OnClick(func() { a.open(item) })
	if active != nil && active.Address == item.Address {
		row.Style(s.Background(selected))
		color = accent
	} else if a.find(item.Address) != nil {
		color = accent
	}
	st := a.program(item)
	row.Children(func() {
		ui.Column().Style(expand, s.Gap(3)).Children(func() {
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				ui.Text(sessionLabel(item)).Style(single, expand, s.FontWeight(s.Medium))
				if text := statusText(st); text != "" {
					ui.Text(text).Style(single, s.MaxWidth(104), a.uiSize(-2), s.TextColor(stateColor(st.State, muted)))
				}
			})
			ui.Text(plainText(item.Directory())).Style(single, a.uiSize(-2), s.TextColor(muted))
		})
		ui.Text(id).Style(a.uiSize(-2), s.TextColor(color), s.NoShrink(true))
	})
}
