package desktop

import (
	"bytes"
	"math"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func TestReplayResize(t *testing.T) {
	for _, mode := range []string{"legacy", "ordered", "unsupported relay"} {
		t.Run(mode, func(t *testing.T) {
			if mode != "legacy" {
				t.Setenv("MYHERDR_FAKE_SIZE_CONTROL", mode)
			}
			testReplayResize(t, mode == "ordered")
		})
	}
}

func testReplayResize(t *testing.T, ordered bool) {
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
	imageRow := func() int {
		frame := v.Image()
		i := bytes.Index(frame.Pix, []byte{255, 0, 255, 255, 255, 0, 255, 255})
		if i < 0 {
			return -1
		}
		return i / frame.Stride
	}
	wait(func() bool { return strings.Contains(term.Text(), "$") })
	var initialRow int
	if ordered {
		wait(func() bool { return imageRow() >= 0 })
		initialRow = imageRow()
	}
	initial, _ := term.Size()
	if initial >= len(line) || !strings.HasPrefix(term.RowText(1), line[initial:]) {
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
	if ordered {
		wait(func() bool { row := imageRow(); return row >= 0 && row < initialRow })
	}
	v.Resize(720, 520)
	wait(func() bool {
		return strings.HasPrefix(term.RowText(1), line[initial:]) && strings.HasPrefix(term.RowText(2), "$")
	})
	if ordered {
		wait(func() bool { return imageRow() == initialRow })
	}
	v.Type("after")
	wait(func() bool { return strings.HasSuffix(term.Text(), "$ after") })
	if strings.Count(term.Text(), "$") != 1 {
		t.Fatal(term.Text())
	}
}

func TestTerminalGridCentered(t *testing.T) {
	fonts := config.DefaultFonts()
	conn, peer := net.Pipe()
	defer peer.Close()
	term, err := terminal.New(terminal.Options{Conn: conn, Font: terminalFont(fonts)})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	pane := &terminalPane{term: term}
	v := ui.NewTester(pane.renderTerminal, 400, 205)
	defer v.Close()
	check := func(scale float32) {
		t.Helper()
		v.Frame()
		v.Frame()
		term.Feed([]byte("\x1b[?25l\x1b[48;2;255;0;255m\x1b[2J\x1b[Hfirst\r\nsecond"))
		v.Frame()
		frame := v.Image()
		mark := []byte{255, 0, 255, 255, 255, 0, 255, 255}
		first, last := bytes.Index(frame.Pix, mark), bytes.LastIndex(frame.Pix, mark)
		if first < 0 {
			t.Fatal("missing terminal background")
		}
		top, bottom := first/frame.Stride, frame.Bounds().Dy()-1-last/frame.Stride
		if top-bottom > 1 || bottom-top > 1 {
			t.Errorf("grid margins: top %d, bottom %d", top, bottom)
		}
		row, padding, _ := term.RowMetrics()
		_, rows := term.Size()
		remaining := float32(frame.Bounds().Dy()) - (2*padding+float32(rows)*row)*scale
		if remaining < -0.01 || remaining >= row*scale {
			t.Errorf("unexpected height left after %d rows: %g", rows, remaining)
		}
	}
	check(1)
	row, padding, _ := term.RowMetrics()
	point := ui.Point{X: 15, Y: pane.view.Bounds().Y + padding + row - 1}
	v.ClickAt(point)
	v.ClickAt(point)
	if got := term.Selection().Text; got != "first" {
		t.Fatalf("selected %q at the bottom of the first row", got)
	}
	term.ClearSelection()
	v.Resize(400, 238)
	check(1)
	fonts.TerminalSize += 3
	term.SetFont(terminalFont(fonts))
	check(1)
	v.SetScale(2)
	v.SetZoom(1.1)
	check(2.2)
}

func TestSidebarCollapseKeepsTerminalHeight(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(config.Config{HC: exe, Fonts: config.DefaultFonts()})
	v := ui.NewTester(a.view, 1100, 680)
	defer v.Close()
	defer a.shutdown()
	a.open(core.Session{Address: "t1"})
	v.Frame()
	before, ok := v.Find("Pane t1")
	if !ok {
		t.Fatal("terminal pane missing")
	}
	if err := v.Click("Hide sidebar (Cmd+B)"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	after, ok := v.Find("Pane t1")
	if !ok || after.Y != before.Y || after.H != before.H || after.X != 4 || after.Y != 4 || after.W != 1092 || after.H != 672 {
		t.Fatalf("terminal bounds before collapse %v, after %v", before, after)
	}
	if _, ok := v.Find("Show sidebar"); ok {
		t.Fatal("sidebar button still visible")
	}
	v.KeyPress(ui.Cmd, ui.KeyB)
	v.Frame()
	if restored, ok := v.Find("Pane t1"); !ok || restored != before {
		t.Fatalf("terminal bounds after restoring sidebar %v, want %v", restored, before)
	}
}

func TestTerminalExit(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(config.Config{HC: exe, Fonts: config.DefaultFonts()})
	v := ui.NewTester(a.view, 1100, 680)
	defer v.Close()
	defer a.shutdown()
	pane := func(id string) core.Pane {
		var p core.Pane
		p.Content.Terminal = id
		return p
	}
	upper := pane("t2")
	upper.Size.Px = 130
	column := core.Pane{Type: "column", Children: []core.Pane{upper, pane("t3")}}
	root := core.Pane{Type: "row", Children: []core.Pane{pane("t1"), column}}
	spec := core.SpaceTab{ID: "tab1", Root: root, Terminals: []string{"t1", "t2", "t3"}}
	a.inventory.Spaces = map[string][]core.Space{"": {{ID: "s1", Tabs: []core.SpaceTab{spec}, Terminals: spec.Terminals}}}
	items := []core.Session{{Address: "t1"}, {Address: "t2"}, {Address: "t3"}, {Address: "dev/t1"}, {Address: "t4"}}
	a.setTerminals(slices.Clone(items))
	a.open(items[3])
	a.open(items[2])
	a.open(items[4])
	a.activate(a.find("t3"))
	v.Frame()
	left, _ := v.Find("Pane t1")
	right, _ := v.Find("Pane t2")
	if left.H <= right.H || right.H != 130 {
		t.Fatal(left, right)
	}
	sibling := a.find("t2")
	a.onEvent(core.Event{Type: "finished", Terminal: "t3"})
	v.Frame()
	remaining, _ := v.Find("Pane t2")
	if a.find("t3") != nil || a.find("t2") != sibling || remaining.H != left.H || v.HasText("Terminal unavailable · t3") {
		t.Fatal("exit did not collapse the fixed-height split", remaining, v.Texts())
	}
	active := a.active.Peek()
	a.onEvent(core.Event{Type: "removed", Terminal: "t3"})
	a.onEvent(core.Event{Type: "snapshot", Terminals: []core.Session{items[0], items[1], items[3], items[4]}})
	v.Frame()
	if active == nil || active.owner != sibling.owner || active != a.active.Peek() || v.HasText("Terminal unavailable · t3") {
		t.Fatal("stale layout or duplicate exit changed focus", v.Texts())
	}
	a.onEvent(core.Event{Type: "removed", Terminal: "t1"})
	v.Frame()
	full, _ := v.Find("Pane t2")
	if a.active.Peek() != sibling || a.find("dev/t1") == nil || full.W < left.W+right.W {
		t.Fatal("survivor did not fill the tab", full, v.Texts())
	}
	a.onEvent(core.Event{Type: "snapshot", Terminals: []core.Session{{Address: "t2", State: "finished"}, items[3], items[4]}})
	v.Frame()
	if len(a.tabs) != 2 || a.active.Peek() != a.find("t4") || a.find("t2") != nil {
		t.Fatal("closing the active tab should select its neighbor", v.Texts())
	}
	a.onEvent(core.Event{Type: "finished", Terminal: "dev/t1"})
	if len(a.tabs) != 1 || a.active.Peek() != a.find("t4") {
		t.Fatal("closing a background tab stole focus")
	}
	a.onEvent(core.Event{Type: "finished", Terminal: "t4"})
	v.Frame()
	if len(a.tabs) != 0 || len(a.panes) != 0 || a.active.Peek() != nil || !v.HasText("Select a session to open a terminal") {
		t.Fatal("last tab did not close", v.Texts())
	}
}

func TestTerminalExitWithoutEvent(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(config.Config{HC: exe, Fonts: config.DefaultFonts()})
	v := ui.NewTester(a.view, 1000, 640)
	defer v.Close()
	defer a.shutdown()
	local := core.Session{Address: "t1", State: "live", Keep: true}
	remote := core.Session{Address: "dev/t1", State: "live"}
	a.open(remote)
	a.open(local)
	p := a.active.Peek()
	a.onEvent(core.Event{Type: "lost", Terminal: "t1"})
	p.disconnected = true
	a.onEvent(core.Event{Type: "snapshot"})
	a.setLiveList(core.Inventory{Machines: []core.Machine{{Name: "dev", State: "unreachable"}}})
	a.syncTabs()
	if a.find("dev/t1") == nil || a.active.Peek() != p || !p.lost {
		t.Fatal("lost or offline terminal closed prematurely")
	}
	local.PID = 17
	a.onEvent(core.Event{Type: "restarted", Terminal: "t1", Data: local})
	resumed := a.find("t1")
	if resumed == nil || resumed == p || resumed.lost {
		t.Fatal("lost pane did not recover")
	}
	resumed.disconnected = true
	a.setLiveList(core.Inventory{Terminals: []core.Session{local}, Machines: []core.Machine{{Name: "dev", State: "connected"}}})
	a.syncTabs()
	if a.find("dev/t1") != nil || a.active.Peek() != resumed {
		t.Fatal("connected list did not distinguish a missing terminal from a dropped stream")
	}
	a.onEvent(core.Event{Type: "snapshot"})
	if len(a.tabs) != 0 || a.active.Peek() != nil {
		t.Fatal("disconnected local pane survived its removal from the snapshot")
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
	if !v.HasText("Terminal unavailable · t3") || len(a.tabs) != 1 || len(a.panes) != 2 {
		t.Fatal(v.Texts(), len(a.tabs), len(a.panes))
	}
	cycle := func(key ui.Key, want string) {
		t.Helper()
		v.KeyPress(ui.Cmd, key)
		v.Frame()
		p := a.active.Peek()
		if p == nil || p.Address != want || p.owner.current != p || !p.view.Focused() {
			t.Fatalf("expected focus on %s after Cmd+%v, got %v", want, key, p)
		}
	}
	cycle(ui.KeyBracketRight, "t1")
	cycle(ui.KeyBracketLeft, "t2")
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
	for _, tc := range []struct{ radius, zoom float32 }{{6, 1}, {16, 2}, {0, 1}, {16, 1}} {
		a.windowRadius.Set(tc.radius)
		v.SetZoom(tc.zoom)
		v.Frame()
		img := v.Image()
		for _, id := range []string{"t2", "t3"} {
			r := bounds(id)
			x, y := int(r.X), int(r.Y)
			bg := img.RGBAAt(x, y-2)
			corner, edge := img.RGBAAt(x+1, y), img.RGBAAt(x+int(tc.radius), y)
			if (corner == bg) != (tc.radius > 0) || edge == bg {
				t.Fatalf("pane %s radius %g zoom %g: corner %v edge %v background %v", id, tc.radius, tc.zoom, corner, edge, bg)
			}
		}
	}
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
	focusedCols, _ := first.term.Size()
	v.Key(ui.Cmd|ui.Shift, ui.KeyEqual)
	v.Frame()
	if c, _ := probe.Size(); c >= cols || math.Abs(float64(bounds("t3").H-198)) > 1 {
		t.Fatalf("unfocused pane did not zoom once: %d -> %d, %v", cols, c, bounds("t3"))
	}
	if c, _ := first.term.Size(); c >= focusedCols {
		t.Fatalf("focused terminal did not resize: %d -> %d", focusedCols, c)
	}
	v.Key(ui.Cmd, ui.Key0)
	v.Frame()
	checkLayout()
	if c, _ := first.term.Size(); c != focusedCols || a.active.Peek() != first {
		t.Fatal("reset did not restore the focused terminal")
	}
	v.Drag(ui.Point{X: 340, Y: 300}, ui.Point{X: 440, Y: 300})
	v.Frame()
	checkLayout()
	if c, _ := first.term.Size(); c >= focusedCols || !first.view.Focused() {
		t.Fatalf("sidebar drag: width=%g, left=%v, cols=%d -> %d, focus=%v", a.side.Width, bounds("t2"), focusedCols, c, first.view.Focused())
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
	v.KeyPress(ui.Cmd|ui.Shift, ui.KeyBracketLeft)
	v.Frame()
	if a.active.Peek() != first {
		t.Fatal("lost pane selection")
	}
	checkLayout()
	cycle(ui.KeyBracketRight, "t2")
	cycle(ui.KeyBracketRight, "t3")
	cycle(ui.KeyBracketLeft, "t2")
	cycle(ui.KeyBracketLeft, "t1")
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
