package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myherdr/internal/config"
	"myherdr/internal/core"
)

func TestSeenAcrossRestart(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "seen")
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	t.Setenv("MYHERDR_FAKE_SEEN", log)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	cfg := config.Config{HC: exe, Fonts: config.DefaultFonts()}
	item := core.Session{Address: "dev/t1", Turn: 8, Labels: map[string]string{"herdr.seen": "7"}, Status: core.ProgramStatus{State: "done"}}
	func() {
		a := newApp(cfg)
		v := ui.NewTester(a.view, 940, 560)
		defer v.Close()
		defer a.shutdown()
		a.setWindowActive(false)
		a.setTerminals([]core.Session{item})
		a.open(item)
		deadline := time.Now().Add(8 * time.Second)
		for !strings.Contains(a.active.Peek().term.Text(), "connected to dev/t1") {
			if time.Now().After(deadline) {
				t.Fatal("terminal did not connect")
			}
			v.Frame()
			time.Sleep(10 * time.Millisecond)
		}
		v.Frame()
		if !a.attention[item.Address].unread {
			t.Fatal("inactive window consumed an unread turn")
		}
		a.setWindowActive(true)
		a.setTerminals([]core.Session{item})
		if a.attention[item.Address].unread {
			t.Fatal("stale snapshot undid the local read")
		}
	}()
	data, err := os.ReadFile(log)
	if err != nil || string(data) != "dev/t1 8\n" {
		t.Fatalf("expected a single shared read before shutdown, got %q, %v", data, err)
	}
	item.Labels["herdr.seen"] = strings.Fields(string(data))[1]
	reopened := newApp(cfg)
	defer reopened.shutdown()
	reopened.setTerminals([]core.Session{item})
	if reopened.program(item).State != "idle" {
		t.Fatal("read turn became unread after restarting")
	}
	reopened.onEvent(core.Event{Type: "turn", Terminal: item.Address, Data: core.Session{Turn: 9}})
	if reopened.program(item).State != "done" {
		t.Fatal("next turn should be unread")
	}
}

func TestSeenVisiblePanes(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "seen")
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	t.Setenv("MYHERDR_FAKE_SEEN", log)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	a := newApp(config.Config{HC: exe, Fonts: config.DefaultFonts()})
	v := ui.NewTester(a.view, 1040, 640)
	defer v.Close()
	defer a.shutdown()
	status := core.ProgramStatus{State: "done"}
	items := []core.Session{
		{Address: "t1", Turn: 2, Status: status, Labels: map[string]string{"herdr.seen": "1"}},
		{Address: "t2", Turn: 3, Status: status},
		{Address: "t3", Turn: 4, Status: status, Labels: map[string]string{"herdr.seen": "3"}},
	}
	a.side.Splits = map[string]core.Pane{"t1": {Type: "row", Children: []core.Pane{terminalLeaf("t1"), terminalLeaf("t2")}}}
	a.setTerminals(items)
	a.setWindowActive(false)
	a.open(items[2])
	a.open(items[0])
	a.setWindowActive(true)
	deadline := time.Now().Add(8 * time.Second)
	for !a.find("t1").ready || !a.find("t2").ready || len(a.seenWrites) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("visible panes did not finish syncing")
		}
		v.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.attention["t1"].unread || !a.attention["t3"].unread {
		t.Fatal("only visible panes should be read", a.attention)
	}
	label := func(value string) {
		a.onEvent(core.Event{Type: "labels", Terminal: "t1", Data: core.Session{Labels: map[string]string{"herdr.seen": value}}})
	}
	label("2")
	label("1")
	a.syncSeen()
	if !a.attention["t1"].unread || len(a.seenWrites) > 0 {
		t.Fatal("overrode another client's mark unread")
	}
	a.setWindowActive(false)
	a.client.HC = filepath.Join(t.TempDir(), "missing-hc")
	a.setWindowActive(true)
	for len(a.seenWrites) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("failed label request never returned")
		}
		v.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !a.attention["t1"].unread || a.attention["t1"].pending {
		t.Fatal("failed request was treated as a successful write")
	}
	a.client.HC = exe
	a.syncSeen()
	a.onEvent(core.Event{Type: "turn", Terminal: "t1", Data: core.Session{Turn: 3}})
	a.onEvent(core.Event{Type: "turn", Terminal: "t1", Data: core.Session{Turn: 3}})
	label("2")
	if a.attention["t1"].unread {
		t.Fatal("previous label acknowledgment overrode the latest read")
	}
	a.flushSeen()
	data, err := os.ReadFile(log)
	if err != nil || strings.Count(string(data), "t2 3\n") != 1 || strings.ReplaceAll(string(data), "t2 3\n", "") != "t1 2\nt1 2\nt1 3\n" {
		t.Fatalf("unexpected read order or duplicate writes: %q, %v", data, err)
	}
}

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
	a.setTerminals(a.inventory.Terminals)
	check("done")
	event("labels", core.Session{Labels: map[string]string{"herdr.seen": "5"}})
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
