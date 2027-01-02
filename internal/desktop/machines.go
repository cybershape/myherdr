package desktop

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"myherdr/internal/core"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var machineIcons = []struct{ key, title string }{
	{"globe", "Globe"},
	{"server.rack", "Server rack"},
	{"cloud", "Cloud"},
	{"macbook", "MacBook"},
	{"macmini", "Mac mini"},
	{"macstudio", "Mac Studio"},
	{"desktopcomputer", "Desktop computer"},
}

var systemMachineIcon func(string) *ui.Bitmap

func machineGlyph(key string, size float32, tint s.Color) {
	if systemMachineIcon != nil {
		if bitmap := systemMachineIcon(key); bitmap != nil {
			w, h := bitmap.Size()
			ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
				scale := min(r.W/float32(w), r.H/float32(h))
				width, height := float32(w)*scale, float32(h)*scale
				dst := ui.Rect{X: r.X + (r.W-width)/2, Y: r.Y + (r.H-height)/2, W: width, H: height}
				p.ImageRegion(bitmap, ui.Rect{}, dst, ui.ImageOptions{Tint: tint})
			})
			return
		}
	}
	switch key {
	case "server.rack":
		key = "server"
	case "desktopcomputer":
		key = "monitor"
	}
	ui.Icon(iconSVG(key)).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.TextColor(tint))
}

func (a *app) machineKey(m core.Machine) string {
	if m.Name == "" {
		return "local:" + a.client.SSH
	}
	if m.ID == "" {
		return "name:" + m.Name
	}
	return m.ID
}

func (a *app) machineIcon(m core.Machine) string {
	key := a.side.MachineIcons[a.machineKey(m)]
	for _, icon := range machineIcons {
		if icon.key == key {
			return key
		}
	}
	if m.Name == "" && a.client.SSH == "" {
		return "desktopcomputer"
	}
	return "server.rack"
}

func (a *app) setMachineIcon(m core.Machine, icon string) {
	key := a.machineKey(m)
	delete(a.side.MachineIcons, key)
	if icon != a.machineIcon(m) {
		if a.side.MachineIcons == nil {
			a.side.MachineIcons = make(map[string]string)
		}
		a.side.MachineIcons[key] = icon
	}
}

func moveMachineKeys[V any](items map[string]V, prefix, oldName, newName string) {
	for key, value := range items {
		if rest, ok := strings.CutPrefix(key, prefix+oldName+"/"); ok {
			delete(items, key)
			if newName != "" {
				items[prefix+newName+"/"+rest] = value
			}
		}
	}
}

func (a *app) changeMachineName(oldName, newName string) {
	moveMachineKeys(a.side.Names, "", oldName, newName)
	moveMachineKeys(a.side.Folders, "", oldName, newName)
	moveMachineKeys(a.side.Closed, "", oldName, newName)
	moveMachineKeys(a.side.Colors, "", oldName, newName)
	moveMachineKeys(a.side.Times, "", oldName, newName)
	moveMachineKeys(a.side.Splits, "", oldName, newName)
	for _, prefix := range []string{"space/", "repo/", "agent/"} {
		moveMachineKeys(a.side.Folded, prefix, oldName, newName)
	}
	if newName != "" {
		a.side.Order[newName] = a.side.Order[oldName]
		a.side.Folded["machine/"+newName] = a.side.Folded["machine/"+oldName]
		if a.inventory.Spaces != nil {
			a.inventory.Spaces[newName] = a.inventory.Spaces[oldName]
		}
	}
	delete(a.side.Order, oldName)
	delete(a.side.Folded, "machine/"+oldName)
	delete(a.inventory.Spaces, oldName)
	delete(a.lastGroups, oldName)
	delete(a.unavailable, oldName)
	a.side.Machines = slices.DeleteFunc(a.side.Machines, func(name string) bool { return name == newName })
	if i := slices.Index(a.side.Machines, oldName); i >= 0 {
		if newName == "" {
			a.side.Machines = slices.Delete(a.side.Machines, i, i+1)
		} else {
			a.side.Machines[i] = newName
		}
	}
	for addr, p := range a.panes {
		if p.Host() != oldName {
			continue
		}
		if newName == "" {
			a.closeTab(p)
		} else {
			item := p.Session
			item.Address = paneAddress(newName, p.ID())
			a.reattach(p, item)
			if a.find(item.Address) != nil {
				delete(a.panes, addr)
			} else {
				a.closeTab(p)
			}
		}
	}
	if newName == "" {
		a.inventory.Terminals = slices.DeleteFunc(a.inventory.Terminals, func(item core.Session) bool { return item.Host() == oldName })
	} else {
		for i, item := range a.inventory.Terminals {
			if item.Host() == oldName {
				a.inventory.Terminals[i].Address = paneAddress(newName, item.ID())
			}
		}
	}
}

func (a *app) machineChanged(old, next core.Machine, icon string) {
	if old.Name != "" {
		delete(a.side.MachineIcons, a.machineKey(old))
		a.changeMachineName(old.Name, next.Name)
	}
	a.inventory.Machines = slices.DeleteFunc(a.inventory.Machines, func(m core.Machine) bool { return m.Name == old.Name || m.Name == next.Name })
	if next.Name != "" {
		a.setMachineIcon(next, icon)
		next.State = old.State
		if next.State == "" {
			next.State = "connecting"
		}
		a.inventory.Machines = append(a.inventory.Machines, next)
	}
	a.sideChanged()
	a.requestRefresh()
}

func machineTarget(m core.Machine) string {
	if m.Via {
		return "Custom command"
	}
	return m.Target
}

type machineEdit struct {
	machine     core.Machine
	add, remove bool
}

func (a *app) saveMachine(form machineEdit, name, target, icon string, finish func(error)) {
	m := form.machine
	if form.add && (target == "" || strings.HasPrefix(target, "-") || strings.ContainsAny(target, " \t\r\n")) {
		finish(errors.New("Enter a valid SSH target."))
		return
	}
	if m.Name != "" {
		if name == "" {
			finish(errors.New("Enter a machine name."))
			return
		}
		if !slices.ContainsFunc(a.inventory.Machines, func(item core.Machine) bool { return item.Name == m.Name && item.ID == m.ID }) {
			finish(errors.New("Machine changed. Reopen the machine list."))
			return
		}
	}
	if !form.add && !form.remove && m.Name == name {
		a.setMachineIcon(m, icon)
		a.sideChanged()
		finish(nil)
		return
	}
	client := a.client
	go func() {
		var result core.Machine
		var err error
		switch {
		case form.add:
			result, err = client.AddMachine(a.ctx, target, name)
		case form.remove:
			err = client.RemoveMachine(a.ctx, m.Name)
		default:
			result, err = client.RenameMachine(a.ctx, m.Name, name)
		}
		a.post(func() {
			if a.ctx.Err() != nil {
				return
			}
			if err == nil {
				a.machineChanged(m, result, icon)
			}
			finish(err)
		})
	}()
}

func (a *app) machineSettings(busy *ui.Signal[bool]) {
	edit := ui.NewSignal[*machineEdit](nil)
	ui.DynamicOn(edit.Get, func(form *machineEdit) {
		if form != nil {
			a.machineForm(*form, busy, func() { edit.Set(nil) })
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("Machines").Style(expand, s.FontSize(16), s.FontWeight(s.Semibold))
			ui.Button("Refresh").OnClick(a.requestRefresh)
			ui.PrimaryButton("Add machine").Style(s.Background(accent), s.TextColor(background)).OnClick(func() {
				edit.Set(&machineEdit{add: true})
			})
		})
		ui.ScrollView().Style(expand, s.Background(background), s.Radius(8)).Children(func() {
			ui.Column().Style(s.Padding(4)).Children(func() {
				ui.Dynamic(func() {
					a.revision.Get()
					machines := slices.Clone(a.inventory.Machines)
					slices.SortFunc(machines, func(x, y core.Machine) int { return cmp.Compare(x.Name, y.Name) })
					for _, m := range append([]core.Machine{{State: "Core host"}}, machines...) {
						a.machineRow(m, edit)
					}
				})
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Dynamic(func() {
				a.revision.Get()
				if a.listErr != "" {
					tooltip(ui.Text(a.listErr).Style(expand, single, s.TextColor(warning)), a.listErr)
				} else {
					ui.Text("Machine changes take effect immediately.").Style(expand, s.TextColor(muted))
				}
			})
			ui.Button("Done").OnClick(func() { a.settingsOpen.Set(false) })
		})
	})
}

func (a *app) machineRow(m core.Machine, edit *ui.Signal[*machineEdit]) {
	name := a.hostName(m.Name)
	ui.Row().Style(s.Height(52), s.Padding(0, 8), s.Align(s.Center), s.Gap(10)).Children(func() {
		machineGlyph(a.machineIcon(m), 19, accent)
		ui.Column().Style(expand, s.Gap(2)).Children(func() {
			tooltip(ui.Text(name).Style(single, s.FontWeight(s.Semibold)), name)
			if target := machineTarget(m); target != "" {
				tooltip(ui.Text(target).Style(single, s.TextColor(muted)), target)
			}
		})
		state := strings.ReplaceAll(m.State, "_", " ")
		if m.Temporary {
			state += " · temporary"
		}
		tooltip(ui.Text(state).Style(s.TextColor(muted), single), m.Why)
		ui.Button("Edit").Label("Edit " + name).OnClick(func() { edit.Set(&machineEdit{machine: m}) })
		if m.Name != "" {
			ui.Button("Remove").Label("Remove " + name).OnClick(func() { edit.Set(&machineEdit{machine: m, remove: true}) })
		}
	})
}

func (a *app) machineForm(form machineEdit, busy *ui.Signal[bool], done func()) {
	m := form.machine
	name := ui.NewSignal(m.Name)
	target := ui.NewSignal("")
	icon := ui.NewSignal(a.machineIcon(m))
	problem := ui.NewSignal("")
	clearProblem := func(_, _ string) { problem.Set("") }
	ui.Watch(name.Get, clearProblem)
	ui.Watch(target.Get, clearProblem)
	title, action := "Edit machine · "+a.hostName(m.Name), "Save changes"
	if form.add {
		title, action = "Add machine", "Add"
		icon.Set("server.rack")
	} else if form.remove {
		title, action = "Remove "+m.Name+"?", "Remove machine"
	}
	ui.Column().Style(expand, s.Gap(14)).Children(func() {
		tooltip(ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Semibold), single), title)
		if form.remove {
			ui.Text("This removes the connection from Herdr Core. Remote terminals will keep running.")
			ui.Text(machineTarget(m)).Style(single, s.TextColor(muted))
			return
		}
		label := func(text string) { ui.Text(text).Style(s.Width(90), s.FontWeight(s.Semibold)) }
		if form.add || m.Name != "" {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				label("Connection")
				if form.add {
					input := ui.TextInput(target).Placeholder("SSH host or user@host:port")
					input.Label("SSH target").Style(expand).Disabled(busy).Focus()
				} else {
					address := machineTarget(m)
					tooltip(ui.Text(address).Style(expand, single), address)
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				label("Name")
				ui.TextInput(name).Placeholder("Defaults to the host name").Label("Machine name").Style(expand).Disabled(busy)
			})
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			label("Icon")
			for _, item := range machineIcons {
				key := item.key
				tooltip(ui.Box().Label("Icon "+key), item.title).Role(ui.RoleButton).Disabled(busy).OnClick(func() { icon.Set(key) }).Style(
					s.Width(38), s.Height(36), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), clickable,
					s.Background(func() s.Color {
						if icon.Get() == key {
							return selected
						}
						return background
					}),
				).Children(func() { machineGlyph(key, 20, foreground) })
			}
		})
		if form.add {
			ui.Text("The remote host needs hc and SSH access without a password prompt.").Style(s.TextColor(muted))
		} else {
			ui.Text("Icons are saved on this computer.").Style(s.TextColor(muted))
		}
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Dynamic(func() {
			msg := problem.Get()
			if busy.Get() {
				msg = "Saving…"
			}
			tooltip(ui.Text(msg).Style(expand, single, s.TextColor(warning)), msg)
		})
		ui.Button("Cancel").Disabled(busy).OnClick(done)
		color := accent
		if form.remove {
			color = sideRed
		}
		ui.PrimaryButton(action).Style(s.Background(color), s.TextColor(background)).Disabled(busy).OnClick(func() {
			if busy.Peek() {
				return
			}
			busy.Set(true)
			a.saveMachine(form, strings.TrimSpace(name.Peek()), strings.TrimSpace(target.Peek()), icon.Peek(), func(err error) {
				busy.Set(false)
				if err != nil {
					problem.Set(err.Error())
					return
				}
				done()
			})
		})
	})
}
