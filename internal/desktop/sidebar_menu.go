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
	zoomShortcuts()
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
		ui.Text("关闭本地标签并从侧栏隐藏。Core 终端将继续运行，可在侧栏顶部右键恢复。")
	case "Remove worktree":
		ui.Text("将移除以下工作树目录并保留分支，未提交的修改会阻止移除。请先停止使用该目录的进程。\n" + w.repo.Root)
	default:
		title := "分支名称"
		if action == "Rename" {
			title = "本地名称，留空恢复默认"
			field.Set(w.name)
		}
		ui.Text(title)
		ui.TextInput(field).OnSubmit(submit).Label(title).Focus()
	}
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		ui.Button("取消").OnClick(func() { a.spaceDialogOpen.Set(false) })
		ui.Button(action).OnClick(submit)
	})
}
