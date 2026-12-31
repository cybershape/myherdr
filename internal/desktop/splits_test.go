package desktop

import (
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo/ui"
)

func TestStandaloneSplitExit(t *testing.T) {
	a := newApp(config.Config{})
	defer a.shutdown()
	root := core.Pane{Type: "row", Children: []core.Pane{terminalLeaf("t1"), terminalLeaf("t2")}}
	a.side.Splits = map[string]core.Pane{"t1": root, "dev/t1": root}
	local := core.Session{Address: "t2"}
	remote := core.Session{Address: "dev/t2"}
	a.setLiveList(core.Inventory{Terminals: []core.Session{local}, Machines: []core.Machine{{Name: "dev", State: "unreachable"}}})
	a.syncTabs()
	layout := func(item core.Session) core.SpaceTab {
		return a.layoutFor(&tab{current: &terminalPane{Session: item}})
	}
	if !slices.Equal(layout(local).Terminals, []string{"t2"}) || !slices.Equal(layout(remote).Terminals, []string{"t1", "t2"}) {
		t.Fatal("missing local pane should collapse without touching an offline remote split")
	}
	a.onEvent(core.Event{Type: "finished", Terminal: local.Address})
	if len(a.side.Splits) != 1 || a.side.Splits["dev/t1"].Type != "row" {
		t.Fatal("finished split was not cleaned up independently")
	}
}

func TestSplitShortcuts(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	t.Setenv("MYHERDR_FAKE_SPLIT", "1")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.HC = exe
	a := newApp(cfg)
	a.loadSidebar()
	a.refreshing = true
	v := ui.NewTester(a.view, 1250, 800)
	defer v.Close()
	defer a.shutdown()
	v.KeyPress(ui.Cmd, ui.KeyD)
	if a.creating {
		t.Fatal("split without a terminal")
	}
	first := core.Session{Address: "dev/t1", Cwd: "/project"}
	top := terminalLeaf("t0")
	top.Size.Px = 150
	spec := core.SpaceTab{ID: "tab", Root: core.Pane{Type: "column", Children: []core.Pane{top, terminalLeaf("t1")}}, Terminals: []string{"t0", "t1"}}
	a.inventory.Spaces = map[string][]core.Space{"dev": {{ID: "s1", Tabs: []core.SpaceTab{spec}, Terminals: spec.Terminals}}}
	a.inventory.Machines = []core.Machine{{Name: "dev", State: "connected"}}
	a.setTerminals([]core.Session{{Address: "dev/t0"}, first, {Address: "t1"}})
	a.open(first)
	v.Frame()
	wait := func(test func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for !test() {
			if time.Now().After(deadline) {
				t.Fatal(a.actionErr, v.Texts())
			}
			time.Sleep(10 * time.Millisecond)
			v.Frame()
		}
	}
	bounds := func(id string) ui.Rect {
		t.Helper()
		r, ok := v.Find("Pane dev/" + id)
		if !ok {
			t.Fatal("missing", id, v.Texts())
		}
		return r
	}
	original := a.find(first.Address)
	wait(func() bool { return strings.Contains(original.term.Text(), "connected") })
	v.KeyPress(ui.Cmd, ui.KeyD)
	wait(func() bool { return !a.creating && a.find("dev/t2") != nil })
	left, right := bounds("t1"), bounds("t2")
	if left.X >= right.X || left.Y != right.Y || math.Abs(float64(left.W-right.W)) > 1 || bounds("t0").H != 150 || a.active.Peek() != a.find("dev/t2") {
		t.Fatal(left, right, bounds("t0"))
	}
	a.onEvent(core.Event{Type: "foreground", Terminal: "dev/t2", Data: core.Session{Cwd: "/child"}})
	v.KeyPress(ui.Cmd|ui.Shift, ui.KeyD)
	wait(func() bool { return !a.creating && a.find("dev/t3") != nil })
	last := a.find("dev/t3")
	wait(func() bool { return strings.Contains(last.term.Text(), "connected") })
	upper, lower := bounds("t2"), bounds("t3")
	if upper.X != lower.X || upper.Y >= lower.Y || math.Abs(float64(upper.H-lower.H)) > 1 || bounds("t1") != left || a.active.Peek() != last || !last.view.Focused() {
		t.Fatal(upper, lower, bounds("t1"), last.view.Focused())
	}
	v.Type("split-input")
	wait(func() bool { return strings.Contains(last.term.Text(), "split-input") })
	if a.find(first.Address) != original || len(a.tabs) != 1 || len(spec.Root.Children[1].Children) != 0 || !slices.Equal(last.owner.layout.Terminals, []string{"t0", "t1", "t2", "t3"}) {
		t.Fatal("split replaced the source or changed the underlying document")
	}
	a.onEvent(core.Event{Type: "snapshot", Terminals: slices.Clone(a.inventory.Terminals)})
	v.Frame()
	if len(a.rowOrder) != 2 || !slices.ContainsFunc(a.rowOrder, func(r *sideTab) bool { return len(r.panes) == 4 && r.contains(last.Address) }) {
		t.Fatal("split did not stay in the same sidebar row", v.Texts())
	}
	adopted := spec
	adopted.Root = core.Pane{Type: "row", Children: []core.Pane{spec.Root, terminalLeaf("t2"), terminalLeaf("t3")}}
	adopted.Terminals = adopted.Root.Terminals()
	a.inventory.Spaces["dev"][0].Tabs[0] = adopted
	a.syncTabs()
	v.Frame()
	if !slices.Equal(last.owner.layout.Root.Terminals(), []string{"t0", "t1", "t2", "t3"}) || bounds("t2") != upper || bounds("t3") != lower {
		t.Fatal("Herdr adoption duplicated panes or replaced the local split axes")
	}
	a.inventory.Spaces["dev"][0].Tabs[0] = spec
	a.closeTab(last)
	a.side.Splits = nil
	a.loadSidebar()
	a.open(last.Session)
	v.Frame()
	if bounds("t1") != left || bounds("t2") != upper || bounds("t3") != lower || len(a.tabs) != 1 {
		t.Fatal("split lost after restoring layout")
	}
	a.onEvent(core.Event{Type: "finished", Terminal: "dev/t3"})
	v.Frame()
	if bounds("t2") != right {
		t.Fatal("split did not collapse")
	}
	a.onEvent(core.Event{Type: "removed", Terminal: "dev/t2"})
	v.Frame()
	if len(a.side.Splits) != 0 || bounds("t1").W <= left.W || bounds("t0").H != 150 {
		t.Fatal("original layout not restored")
	}
}
