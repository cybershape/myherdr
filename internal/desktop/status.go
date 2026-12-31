package desktop

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"myherdr/internal/core"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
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

func stateColor(state string, fallback s.Color) s.Color {
	switch state {
	case "blocked", "error":
		return warning
	case "done":
		return accent
	case "working":
		return s.Hex("#83baff")
	}
	return fallback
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
	lines := []string{item.Address + "  " + sessionLabel(item), plainText(item.Directory())}
	if item.Keep {
		lines = append(lines, "Core 已启用恢复")
	}
	add := func(id string, st core.ProgramStatus) {
		if st.State != "" {
			lines = append(lines, plainText(strings.Join([]string{id, st.App, statusText(st), st.Title, st.Msg}, " ")))
		}
	}
	add("", a.program(item))
	for _, id := range slices.Sorted(maps.Keys(item.Records)) {
		add(id, item.Records[id])
	}
	return strings.Join(lines, "\n")
}

func (a *app) activity(t *terminalPane) string {
	st := a.program(t.Session)
	if st.State != "" {
		progress := ""
		if st.Progress == nil {
			progress = t.progress
		}
		return plainText(strings.Join([]string{st.App, statusText(st), progress, st.Msg}, " "))
	}
	if t.progress != "" {
		return t.progress
	}
	if t.shell.Phase == terminal.ShellRunning {
		return "命令执行中"
	}
	if t.shell.HasExitCode {
		return fmt.Sprintf("退出码 %d", t.shell.ExitCode)
	}
	return ""
}
