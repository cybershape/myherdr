package desktop

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"myherdr/internal/core"

	"github.com/egoist/mygo/plugins/terminal"
)

func plainText(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) {
			return ' '
		}
		return r
	}, text)
	return strings.Join(strings.Fields(text), " ")
}

func priority(state string) int {
	switch state {
	case "blocked", "error":
		return 4
	case "done":
		return 3
	case "working":
		return 2
	case "idle":
		return 1
	}
	return 0
}

func (a *app) program(item core.Session) core.ProgramStatus {
	st := item.Status
	switch st.State {
	case "", "working", "blocked":
	case "error":
		st.State, st.Kind = "blocked", "error"
	default:
		st.State = "idle"
		if a.attention[item.Address].unread {
			st.State = "done"
		}
	}
	return st
}

func statusText(st core.ProgramStatus) string {
	var text string
	switch st.State {
	case "working":
		text = "工作中"
	case "blocked":
		switch st.Kind {
		case "error":
			text = "等待处理"
		case "permission":
			text = "等待授权"
		case "auth":
			text = "等待登录"
		case "question":
			text = "等待回答"
		default:
			text = "等待输入"
		}
	case "idle":
		text = "空闲"
	case "done":
		text = "已完成"
	case "error":
		text = "出错"
	default:
		return ""
	}
	if st.Progress != nil && *st.Progress >= 0 && *st.Progress <= 100 && (st.State == "working" || st.State == "blocked") {
		text += fmt.Sprintf(" %d%%", *st.Progress)
	}
	return text
}

func (a *app) details(item core.Session) string {
	st := a.program(item)
	name := programName(item)
	lines := []string{plainText(name + " " + statusText(st))}
	title := sessionLabel(item)
	if title != name && title != item.Address {
		lines = append(lines, title)
	}
	if msg := plainText(st.Msg); msg != "" && msg != title {
		lines = append(lines, msg)
	}
	if p := a.find(item.Address); p != nil {
		switch {
		case p.progress != "" && st.Progress == nil:
			lines = append(lines, p.progress)
		case st.State == "" && p.shell.Phase == terminal.ShellRunning:
			lines = append(lines, "命令执行中")
		case st.State == "" && p.shell.HasExitCode:
			lines = append(lines, fmt.Sprintf("退出码 %d", p.shell.ExitCode))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(item.Records)) {
		record := item.Records[id]
		if record.State == "" {
			continue
		}
		description := plainText(record.Title)
		if msg := plainText(record.Msg); msg != "" && msg != description {
			description = plainText(description + " " + msg)
		}
		if description == "" {
			description = id
		}
		lines = append(lines, plainText("附加任务 "+record.App+" "+statusText(record)+" · "+description))
	}
	lines = append(lines, "")
	if dir := plainText(item.Directory()); dir != "" {
		lines = append(lines, "目录    "+dir)
	}
	lines = append(lines, "终端    "+item.Address)
	return strings.Join(lines, "\n")
}
