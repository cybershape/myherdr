package desktop

import (
	"slices"
	"strings"
	"testing"

	"myherdr/internal/config"
	"myherdr/internal/core"
)

func TestProgressScanner(t *testing.T) {
	var p progressScanner
	var got []string
	b := []byte("text\x1b]9;4;1;0\a\x1b]9;4;2;22\x1b\\\x1b]9;4;3;\a\x1b]9;4;4;90\a\x1b]9;4;1;200\a\x1b]9;4;1;4\x18\a\x1b]9;4;1;" + strings.Repeat("0", 1024) + "\a\x1b]0;hello\a\x1b]9;4;0;\a")
	for _, c := range b {
		p.feed([]byte{c}, func(v string) { got = append(got, v) })
	}
	if !slices.Equal(got, []string{"0%", "Error 22%", "In progress", "Paused 90%", ""}) {
		t.Fatal(got)
	}
}

func TestAgentStatus(t *testing.T) {
	zero := 0
	item := core.Session{Address: "dev/t1", Title: "shell", Status: core.ProgramStatus{State: "working", Title: "构建\n任务", App: "maki", Progress: &zero}, Records: map[string]core.ProgramStatus{"test": {State: "blocked", Kind: "question", Msg: "继续？"}}}
	a := newApp(config.Config{})
	defer a.shutdown()
	a.setTerminals([]core.Session{item})
	if st := a.program(item); st.State != "working" || st.Progress == nil || *st.Progress != 0 {
		t.Fatal(st)
	}
	if a.details(item) != "构建 任务\n\nTerminal    dev/t1" {
		t.Fatal(a.details(item))
	}
	a.updateSession("status", item.Address, core.Session{Status: core.ProgramStatus{State: "done"}})
	latest := a.inventory.Terminals[0]
	if a.program(latest).State != "done" || sessionLabel(latest) != "shell" || len(latest.Records) != 0 {
		t.Fatal(latest)
	}
	item.Status = core.ProgramStatus{App: "maki", State: "idle"}
	item.Title = ""
	if got := a.details(item); got != "Terminal    dev/t1" {
		t.Fatalf("unexpected idle tooltip %q", got)
	}
}
