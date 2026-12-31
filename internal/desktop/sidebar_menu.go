package desktop

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) spaceMenu(m *ui.Menu, w *sideSpace, away bool) {
	add := func(action string) {
		m.Item(action).OnClick(func() { a.dialogSpace = w; a.dialogAction = action; a.spaceDialogOpen.Set(true) })
	}
	add("Rename")
	if !away && w.repo.Common != "" {
		add("New worktree")
		add("Open worktree")
		if w.repo.Linked {
			add("Remove worktree")
		}
	}
	add("Close")
}
func (a *app) spaceDialog(dialog ui.Element) {
	a.zoomShortcuts()
	w, action := a.dialogSpace, a.dialogAction
	if w == nil {
		return
	}
	dialog.Style(s.Width(410), s.Padding(20), s.Gap(14), s.Background(panel), s.TextColor(sideText), a.uiFont())
	ui.Text(action+" · "+w.name).Style(single, s.FontWeight(s.Semibold))
	field := ui.NewSignal("")
	submit := func() {
		value := strings.TrimSpace(field.Peek())
		key := w.key.String()
		switch action {
		case "Rename":
			if value == "" {
				delete(a.side.Names, key)
			} else {
				a.side.Names[key] = value
			}
			a.sideChanged()
		case "Close":
			a.side.Closed[key] = true
			for _, item := range w.terminals {
				if t := a.find(item.Address); t != nil {
					a.closeTab(t)
				}
			}
			a.sideChanged()
		default:
			if value == "" && action != "Remove worktree" {
				return
			}
			client := a.client
			go func() {
				cwd, err := client.Worktree(a.ctx, w.key.host, w.repo, action, value)
				a.post(func() {
					if a.ctx.Err() != nil {
						return
					}
					if err != nil {
						a.actionErr = err.Error()
						a.changed()
						return
					}
					if cwd != "" {
						a.newSpace(w.key.host, cwd)
					} else {
						a.side.Closed[key] = true
						a.sideChanged()
					}
				})
			}()
		}
		a.spaceDialogOpen.Set(false)
	}
	switch action {
	case "Close":
		ui.Text("This closes local tabs and hides the space. Terminals keep running in Core. Right-click the sidebar header to restore hidden spaces.")
	case "Remove worktree":
		ui.Text("This removes the worktree directory below and keeps the branch. Uncommitted changes will block removal. Stop any processes using this directory first.\n" + w.repo.Root)
	default:
		title := "Branch name"
		if action == "Rename" {
			title = "Local name (leave blank to restore the default)"
			field.Set(w.name)
		}
		ui.Text(title)
		ui.TextInput(field).OnSubmit(submit).Label(title).Focus()
	}
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		ui.Button("Cancel").OnClick(func() { a.spaceDialogOpen.Set(false) })
		ui.Button(action).OnClick(submit)
	})
}
