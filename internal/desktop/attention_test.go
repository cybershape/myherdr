package desktop

import (
	"testing"

	"myherdr/internal/config"
	"myherdr/internal/core"
)

func TestSharedSeenAndMainStatus(t *testing.T) {
	a := newApp(config.Config{})
	defer a.shutdown()
	item := core.Session{Address: "t9wj", Turn: 4, Labels: map[string]string{"herdr.seen": "4"}, Status: core.ProgramStatus{State: "done"}, Records: map[string]core.ProgramStatus{"build": {State: "error"}}}
	a.setTerminals([]core.Session{item})
	check := func(want string) {
		t.Helper()
		if got := a.program(a.inventory.Terminals[0]).State; got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
	event := func(kind string, data core.Session) {
		a.onEvent(core.Event{Type: kind, Terminal: item.Address, Data: data})
	}
	check("idle")
	event("status", core.Session{Status: core.ProgramStatus{State: "working"}})
	check("working")
	event("status", core.Session{Status: core.ProgramStatus{State: "done"}})
	check("idle")
	event("turn", core.Session{Turn: 5})
	check("done")
	event("labels", core.Session{Labels: map[string]string{"herdr.seen": "5"}})
	check("idle")
	event("labels", core.Session{Labels: map[string]string{"herdr.seen": "4"}})
	check("done")
	a.markSeen(item.Address)
	check("idle")
	a.setTerminals(a.inventory.Terminals)
	check("idle")
	event("turn", core.Session{Turn: 6})
	check("done")
	event("status", core.Session{Status: core.ProgramStatus{State: "error"}})
	check("blocked")
	event("status", core.Session{Records: item.Records})
	check("")
}

func TestLiveSessionChanges(t *testing.T) {
	a := newApp(config.Config{})
	defer a.shutdown()
	item := core.Session{Address: "dev/t9", Turn: 8, Status: core.ProgramStatus{State: "done"}}
	a.onEvent(core.Event{Type: "created", Terminal: item.Address, Data: item})
	if len(a.inventory.Terminals) != 1 || a.program(item).State != "idle" {
		t.Fatal(a.inventory)
	}
	item.Labels = map[string]string{"herdr.seen": "7"}
	a.onEvent(core.Event{Type: "record", Terminal: item.Address, Data: item})
	if a.program(item).State != "done" {
		t.Fatal(a.inventory)
	}
	a.onEvent(core.Event{Type: "foreground", Terminal: item.Address, Data: core.Session{Name: "vim", Cwd: "/src"}})
	if got := a.inventory.Terminals[0]; got.Directory() != "/src" || got.Foreground.Name != "vim" {
		t.Fatal(got)
	}
	a.onEvent(core.Event{Type: "finished", Terminal: item.Address})
	if len(a.inventory.Terminals) != 0 || len(a.attention) != 0 {
		t.Fatal(a.inventory)
	}
	a.onEvent(core.Event{Type: "snapshot", Terminals: []core.Session{item, {Address: "t2", State: "finished"}}})
	if len(a.inventory.Terminals) != 1 || a.program(item).State != "done" {
		t.Fatal(a.inventory)
	}
	a.onEvent(core.Event{Type: "snapshot", Terminals: []core.Session{}})
	if len(a.inventory.Terminals) != 0 || len(a.attention) != 0 {
		t.Fatal(a.inventory)
	}
}
