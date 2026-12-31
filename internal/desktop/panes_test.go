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

func TestReplayResize(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	line := strings.Repeat("0123456789", 7)
	t.Setenv("MYHERDR_FAKE_LINE", line)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.HC, err = os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	v := ui.NewTester(a.view, 720, 520)
	defer v.Close()
	defer a.shutdown()
	a.open(core.Session{Address: "t1"})
	term := a.active.Peek().term
	wait := func(test func() bool) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for !test() {
			v.Frame()
			if time.Now().After(deadline) {
				t.Fatalf("grid %+v: %q", term.Viewport(), term.Text())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait(func() bool { return strings.Contains(term.Text(), "$") })
	initial, _ := term.Size()
	if initial >= len(line) || strings.Contains(term.Text(), line) {
		t.Fatal("expected a line broken in the first paint")
	}
	for _, width := range []float32{850, 1110, 990, 1380} {
		v.Resize(width, 760)
		v.Frame()
		v.Frame()
	}
	wait(func() bool {
		return strings.HasPrefix(term.RowText(0), line) && strings.HasPrefix(term.RowText(1), "$")
	})
	v.Resize(720, 520)
	wait(func() bool {
		return strings.HasPrefix(term.RowText(1), line[initial:]) && !strings.Contains(term.Text(), line)
	})
	v.Type("after")
	wait(func() bool { return strings.HasSuffix(term.Text(), "$ after") })
	if strings.Count(term.Text(), "$") != 1 {
		t.Fatal(term.Text())
	}
}

func TestSplitPanes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	t.Setenv("MYHERDR_FAKE_LAYOUT", `{"result":{"value":{"spaces":[{"id":"s1","name":"dev","tabs":[{"id":"tab1","name":"myherdr","root":{"type":"row","children":[
		{"type":"block","content":{"terminal":"t2"},"size":{"weight":0.6}},
		{"type":"block","hidden":true,"content":{"terminal":"t4"}},
		{"type":"column","size":{"weight":0.4},"children":[{"type":"block","size":{"px":180},"content":{"terminal":"t3"}},{"type":"block","content":{"terminal":"t1"}}]}
	]}}]}]}}}`)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.HC, err = os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	v := ui.NewTester(a.view, 1280, 800)
	defer v.Close()
	defer a.shutdown()
	a.inventory, err = a.client.List(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	spec := &a.inventory.Spaces[""][0].Tabs[0]
	if !slices.Equal(spec.Terminals, []string{"t2", "t3", "t1"}) {
		t.Fatal(spec.Terminals)
	}
	a.changed()
	v.Frame()
	if err := v.Click("t2"); err != nil {
		t.Fatal(err, v.Texts())
	}
	if !v.HasText("终端不可用 · t3") || len(a.tabs) != 1 || len(a.panes) != 2 {
		t.Fatal(v.Texts(), len(a.tabs), len(a.panes))
	}
	a.onEvent(core.Event{Type: "created", Terminal: "t3", Data: core.Session{Name: "zsh"}})
	v.Frame()
	bounds := func(id string) ui.Rect {
		t.Helper()
		r, ok := v.Find("Pane " + id)
		if !ok {
			t.Fatalf("missing %s: %v", id, v.Texts())
		}
		return r
	}
	checkLayout := func() {
		t.Helper()
		left, top, bottom := bounds("t2"), bounds("t3"), bounds("t1")
		if left.X >= top.X || top.X != bottom.X || left.Y != top.Y || top.Y >= bottom.Y || math.Abs(float64(left.W-1.5*top.W)) > 2 || top.H != 180 || left.H != bottom.Y+bottom.H-left.Y {
			t.Fatalf("left %v, top %v, bottom %v", left, top, bottom)
		}
	}
	checkLayout()
	v.Resize(1160, 680)
	v.Frame()
	checkLayout()
	wait := func(check func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for !check() {
			if time.Now().After(deadline) {
				t.Fatal(v.Texts(), a.actionErr, a.listErr)
			}
			time.Sleep(10 * time.Millisecond)
			v.Frame()
		}
	}
	for _, id := range spec.Terminals {
		p := a.find(id)
		wait(func() bool { return strings.Contains(p.term.Text(), "connected to "+id) })
	}
	probe := a.find("t2").term
	cols, rows := probe.Size()
	line := strings.Repeat("a", cols+5)
	probe.Feed([]byte("\r\n" + line + "\r\n"))
	v.Resize(1820, 930)
	wait(func() bool {
		c, r := probe.Size()
		return c > cols && r > rows && strings.HasPrefix(probe.RowText(2), line)
	})
	v.Resize(1160, 680)
	wait(func() bool {
		c, r := probe.Size()
		return c == cols && r == rows && strings.HasPrefix(probe.RowText(3), "aaaaa")
	})
	v.ClickAt(bounds("t1").Center())
	first := a.find("t1")
	if a.active.Peek() != first {
		t.Fatal("click did not change focus")
	}
	v.Type("only-here")
	wait(func() bool { return strings.Contains(first.term.Text(), "only-here") })
	if strings.Contains(a.find("t2").term.Text(), "only-here") || strings.Contains(a.find("t3").term.Text(), "only-here") {
		t.Fatal("input leaked to another pane")
	}
	a.open(core.Session{Address: "dev/t1"})
	v.Frame()
	if len(a.tabs) != 2 || a.active.Peek().Address != "dev/t1" {
		t.Fatal("remote address collided")
	}
	a.cycle(-1)
	v.Frame()
	if a.active.Peek() != first {
		t.Fatal("lost pane selection")
	}
	checkLayout()
	other := a.find("t2")
	a.onEvent(core.Event{Type: "restarted", Terminal: "t2", Data: core.Session{PID: 88, Keep: true}})
	v.Frame()
	if a.find("t2") == other || a.active.Peek() != first {
		t.Fatal("reconnecting sibling stole focus")
	}
	checkLayout()
	v.Type("-again")
	wait(func() bool { return strings.Contains(first.term.Text(), "only-here-again") })
	children := slices.Clone(spec.Root.Children)
	slices.Reverse(children)
	spec.Root.Children = children
	a.syncTabs()
	v.Frame()
	if bounds("t2").X <= bounds("t1").X || a.find("t1") != first {
		t.Fatal("layout reorder failed")
	}
	spec.Root = children[2]
	spec.Terminals = []string{"t2"}
	a.syncTabs()
	v.Frame()
	if a.active.Peek() != a.find("t2") || a.find("t1") != nil || a.find("t3") != nil {
		t.Fatal("stale panes after unsplit")
	}
	a.open(core.Session{Address: "t1"})
	v.Frame()
	standalone := a.active.Peek()
	spec.Root = core.Pane{Type: "row", Children: []core.Pane{children[0].Children[1], children[2]}}
	spec.Terminals = []string{"t1", "t2"}
	a.syncTabs()
	v.Frame()
	if len(a.tabs) != 2 || a.active.Peek() != standalone || standalone.owner.current != standalone || bounds("t1").X >= bounds("t2").X {
		t.Fatal("merging open tabs lost the active pane")
	}
	v.KeyPress(ui.Cmd, ui.KeyW)
	if len(a.tabs) != 1 || len(a.panes) != 1 || a.active.Peek().Address != "dev/t1" {
		t.Fatal("wrong terminal after close")
	}
}
