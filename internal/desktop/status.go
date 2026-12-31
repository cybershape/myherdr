package desktop

import (
	"fmt"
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

func (a *app) details(item core.Session) string {
	st := item.Status
	var lines []string
	title := sessionLabel(item)
	if title != programName(item) && title != item.Address {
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
			lines = append(lines, "Command running")
		case st.State == "" && p.shell.HasExitCode:
			lines = append(lines, fmt.Sprintf("Exit code %d", p.shell.ExitCode))
		}
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	if dir := plainText(item.Directory()); dir != "" {
		lines = append(lines, "Directory    "+dir)
	}
	lines = append(lines, "Terminal    "+item.Address)
	return strings.Join(lines, "\n")
}
