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
		text = "Working"
	case "blocked":
		switch st.Kind {
		case "error":
			text = "Needs attention"
		case "permission":
			text = "Waiting for approval"
		case "auth":
			text = "Waiting for sign-in"
		case "question":
			text = "Waiting for an answer"
		default:
			text = "Waiting for input"
		}
	case "idle":
		text = "Idle"
	case "done":
		text = "Done"
	case "error":
		text = "Error"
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
			lines = append(lines, "Command running")
		case st.State == "" && p.shell.HasExitCode:
			lines = append(lines, fmt.Sprintf("Exit code %d", p.shell.ExitCode))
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
		lines = append(lines, plainText("Subtask "+record.App+" "+statusText(record)+" · "+description))
	}
	lines = append(lines, "")
	if dir := plainText(item.Directory()); dir != "" {
		lines = append(lines, "Directory    "+dir)
	}
	lines = append(lines, "Terminal    "+item.Address)
	return strings.Join(lines, "\n")
}
