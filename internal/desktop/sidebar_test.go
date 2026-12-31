package desktop

import (
	"math"
	"os"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myherdr/internal/config"
	"myherdr/internal/core"
)

func sidebarFixture(a *app) {
	a.inventory = core.Inventory{
		Machines: []core.Machine{{Name: "dev", State: "connected"}, {Name: "staging", State: "unreachable"}, {Name: "builder", State: "connected"}, {Name: "temporary", Temporary: true}},
		Spaces: map[string][]core.Space{"": {
			{ID: "s1", Name: "myherdr", Terminals: []string{"t1", "t2", "t3"}, Tabs: []core.SpaceTab{{Terminals: []string{"t1"}}, {Terminals: []string{"t2", "t3"}}}},
			{ID: "s2", Name: "dotfiles", Terminals: []string{"t4"}},
			{ID: "s3", Name: "feature", Terminals: []string{"t5"}},
		}, "dev": {{ID: "s1", Name: "backend", Terminals: []string{"t1"}}}},
		Terminals: []core.Session{
			{Address: "t1", Cwd: "/repo", Status: core.ProgramStatus{App: "maki", State: "working", Title: "重构左侧栏", Msg: "检查交互"}},
			{Address: "t2", Name: "air"}, {Address: "t3", Name: "zsh"},
			{Address: "t4", Status: core.ProgramStatus{App: "codex", State: "idle", Title: "Review changes"}},
			{Address: "t5", Cwd: "/feature", Status: core.ProgramStatus{App: "claude", State: "working", Title: "Fix rendering"}},
			{Address: "t6", Parent: "t1", Status: core.ProgramStatus{App: "maki", State: "blocked", Title: "等待授权"}},
			{Address: "t7", Parent: "t1", Name: "build"},
			{Address: "dev/t1", Status: core.ProgramStatus{App: "maki", State: "done", Title: "Run tests"}},
		}}
	a.repos[location{"", "/repo"}] = core.Repository{Name: "myherdr", Common: "/repo/.git", Branch: "main", Ahead: 2}
	a.repos[location{"", "/feature"}] = core.Repository{Name: "myherdr", Common: "/repo/.git", Branch: "feature", Linked: true}
	a.attention["dev/t1"] = attention{unread: true}
	a.updateSidebar()
	a.changed()
}

func TestSidebarUIFont(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	defer a.shutdown()
	sidebarFixture(a)
	v := ui.NewTester(a.view, 1060, 920)
	defer v.Close()
	custom := cfg.Fonts
	custom.UIFamily, custom.UISize = "monospace", config.MaxUISize
	for _, fonts := range []config.Fonts{cfg.Fonts, custom, cfg.Fonts} {
		if err := a.saveSettings(fonts, cfg.HC, "system"); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		ref := ui.NewTester(func() {
			ui.Column().Style(s.Align(s.Start), s.Font(fonts.UIFamily), s.FontSize(fonts.UISize)).Children(func() {
				ui.Text("myherdr")
				ui.Text("↑2")
				ui.Text("等待授权")
			})
		}, 300, 200)
		for _, label := range []string{"myherdr", "↑2", "等待授权"} {
			got, ok := v.Find(label)
			want, found := ref.Find(label)
			if !ok || !found || got.H != want.H || (label != "等待授权" && got.W != want.W) {
				t.Errorf("%q at %q %.0f: sidebar %v, reference %v", label, fonts.UIFamily, fonts.UISize, got, want)
			}
		}
		ref.Close()
	}
}

func TestSessionTooltip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	defer a.shutdown()
	sidebarFixture(a)
	item := &a.inventory.Terminals[0]
	item.Keep = true
	item.Records = map[string]core.ProgramStatus{"task/call_123": {App: "maki", State: "done", Title: "测试", Msg: "测试"}}
	const text = "maki 工作中\n重构左侧栏\n检查交互\n附加任务 maki 已完成 · 测试\n\n目录    /repo\n终端    t1"
	if got := a.details(*item); got != text {
		t.Fatalf("unexpected tooltip %q", got)
	}
	v := ui.NewTester(a.view, 1060, 920)
	defer v.Close()
	custom := cfg.Fonts
	custom.UIFamily, custom.UISize, custom.UIWeight = "monospace", 17, 700
	for _, fonts := range []config.Fonts{cfg.Fonts, custom, cfg.Fonts} {
		v.MoveTo(ui.Point{X: 800, Y: 600})
		if err := a.saveSettings(fonts, cfg.HC, "system"); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		if err := v.Hover("t1"); err != nil {
			t.Fatal(err)
		}
		v.Advance(time.Second)
		v.Frame()
		ref := ui.NewTester(func() {
			ui.Column().Style(s.Align(s.Start), s.Font(fonts.UIFamily), s.FontSize(fonts.UISize), s.FontWeight(s.Weight(fonts.UIWeight))).Children(func() { ui.Text(text) })
		}, 304, 400)
		got, ok := v.Find(text)
		want, found := ref.Find(text)
		ref.Close()
		if !ok || !found || math.Abs(float64(got.W-want.W)) > 0.01 || math.Abs(float64(got.H-want.H)) > 0.01 {
			t.Fatalf("tooltip %v, expected %v for %+v", got, want, fonts)
		}
	}
}

func TestSidebarWidth(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	open := func() (*app, *ui.Tester) {
		a := newApp(cfg)
		a.loadSidebar()
		sidebarFixture(a)
		v := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(a.shutdown)
		t.Cleanup(v.Close)
		return a, v
	}
	check := func(v *ui.Tester, want float32) {
		t.Helper()
		v.Frame()
		row, ok := v.Find("本机 / myherdr")
		if got := row.W + 2*row.X; !ok || got < want-1 || got > want+1 {
			t.Fatalf("sidebar width %g, want %g", got, want)
		}
	}
	a, v := open()
	check(v, 340)
	v.SetZoom(1.5)
	check(v, 510)
	v.PressButton(ui.Point{X: 510, Y: 250}, 0, 1)
	v.MoveTo(ui.Point{X: 570, Y: 250})
	check(v, 570)
	v.MoveTo(ui.Point{X: 630, Y: 250})
	v.ReleaseButton(ui.Point{X: 630, Y: 250}, 0)
	check(v, 630)
	v.Advance(250 * time.Millisecond)
	b, restored := open()
	if b.side.Width != 420 || a.actionErr != "" {
		t.Fatalf("restored width %g, save error %s", b.side.Width, a.actionErr)
	}
	check(restored, 420)
	v.Key(ui.Cmd, ui.Key0)
	check(v, 420)
	v.KeyPress(ui.Cmd, ui.KeyB)
	v.KeyPress(ui.Cmd, ui.KeyB)
	check(v, 420)
	v.Resize(650, 600)
	check(v, 357.5)
	v.Resize(1280, 800)
	check(v, 420)
	v.SetZoom(0.8)
	check(v, 336)
	v.Drag(ui.Point{X: 336, Y: 280}, ui.Point{X: 60, Y: 280})
	check(v, 160)
	p := ui.Point{X: 160, Y: 280}
	v.PressButton(p, 0, 2)
	v.ReleaseButton(p, 0)
	check(v, 272)
	if a.side.Width != defaultSidebarWidth {
		t.Fatal("double click did not reset saved width")
	}
}

func TestSidebarSpacing(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	sidebarFixture(a)
	v := ui.NewTester(a.view, 1060, 920)
	defer v.Close()
	bounds := func(label string) ui.Rect {
		t.Helper()
		r, ok := v.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return r
	}
	for _, size := range []float32{13, config.MinUISize, config.MaxUISize, 13} {
		fonts := a.fonts.Peek()
		fonts.UISize = size
		a.fonts.Set(fonts)
		v.Frame()
		space, tab, child := bounds("本机 / myherdr"), bounds("t1"), bounds("t6")
		avatar := bounds("Fold 本机 / myherdr")
		check := func(name string, got, want float32) {
			t.Helper()
			if got < want-1 || got > want+1 {
				t.Errorf("UI size %g: %s = %g, want %g", size, name, got, want)
			}
		}
		check("space height", space.H, 30*size/13)
		check("tab height", tab.H, 2*size)
		check("row gap", child.Y-tab.Y-tab.H, 4*size/13)
		check("padding", avatar.X-space.X, 8*size/13)
		check("icon gap", bounds("myherdr").X-avatar.X-avatar.W, 8*size/13)
		check("indent", bounds("Sub-agents t1").X-avatar.X, 20*size/13)
		check("nested indent", bounds("等待授权").X-bounds("重构左侧栏 · 检查交互").X, 20*size/13)
		check("sidebar width", space.W+2*space.X, 340)
	}
}

func TestSidebarTree(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	a.loadSidebar()
	defer a.shutdown()
	sidebarFixture(a)
	v := ui.NewTesterWith(a.view, 1060, 920, ui.TesterOptions{Dark: true})
	defer v.Close()
	v.Frame()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	for _, s := range []string{"This computer", "air | zsh", "重构左侧栏 · 检查交互", "↑2", "UNREACHABLE MACHINES", "IDLE MACHINES", "New space there"} {
		if !v.HasText(s) {
			t.Fatal(s, v.Texts())
		}
	}
	if v.HasText("temporary") || v.HasText("Show inbox") || len(a.agentOrder) != 4 || a.agentOrder[1].Address != "t5" {
		t.Fatal(v.Texts())
	}
	if w := a.spaceOrder[0]; w.count != 6 || w.rows[0].state != "blocked" || len(w.children) != 1 || w.rows[1].lead.Address != "t2" {
		t.Fatal(w)
	}
	click("Sub-agents t1")
	if !v.HasText("等待授权") || slices.Contains(v.Texts(), "build") {
		t.Fatal(v.Texts())
	}
	click("Worktrees myherdr")
	if v.HasText("feature") || len(a.agentOrder) != 3 {
		t.Fatal(v.Texts())
	}
	click("Fold 本机 / myherdr")
	if v.HasText("air | zsh") || a.agentOrder[0].Address != "t4" {
		t.Fatal(v.Texts())
	}
	click("Idle machines")
	if v.HasText("builder") {
		t.Fatal(v.Texts())
	}
	click("Hide sidebar (Cmd+B)")
	if v.HasText("dotfiles") {
		t.Fatal(v.Texts())
	}
	a.unavailable["dev"] = true
	a.inventory.Terminals = slices.DeleteFunc(a.inventory.Terminals, func(p core.Session) bool { return p.Host() == "dev" })
	a.changed()
	v.Frame()
	if len(a.agentOrder) != 2 {
		t.Fatal("hidden navigation lost offline agent")
	}
	v.KeyPress(ui.Cmd, ui.KeyB)
	if !v.HasText("Run tests") || !v.HasText("dotfiles") {
		t.Fatal(v.Texts())
	}
	v.KeyPress(ui.Alt, ui.Key0)
	if _, ok := v.Find("alt+1"); !ok {
		t.Fatal("missing agent badge")
	}
	if err := v.RightClick("本机 / dotfiles"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("Rename"); err != nil {
		t.Fatal(err, v.Menu())
	}
	v.KeyPress(ui.Cmd, ui.KeyA)
	v.Type("config")
	v.KeyPress(0, ui.KeyEnter)
	if !v.HasText("config") {
		t.Fatal(v.Texts())
	}
	first, _ := v.Find("本机 / myherdr")
	second, _ := v.Find("本机 / config")
	v.Drag(first.Center(), second.Center())
	if !slices.Equal(a.side.Order[""], []string{"s2", "s1", "s3"}) {
		t.Fatal(a.side.Order)
	}
	b := newApp(cfg)
	b.loadSidebar()
	defer b.shutdown()
	if !b.side.Folded["space//s1"] || b.side.Names["/s2"] != "config" || b.side.Hidden {
		t.Fatal(b.side)
	}
}
func TestSidebarAssets(t *testing.T) {
	entries, _ := iconFiles.ReadDir("icons")
	for _, f := range entries {
		name := f.Name()
		if iconSVG(name[:len(name)-4]) == nil {
			t.Error(name)
		}
	}
	if age(time.Now().Add(-time.Hour)) != "1h" {
		t.Fatal("duration")
	}
}

func TestSidebarRepository(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := core.Client{HC: exe}
	repo, err := c.Repository(t.Context(), "dev", "/feature")
	if err != nil || !repo.Linked || repo.Ahead != 2 || repo.Behind != 3 || repo.Name != "repo" || repo.Branch != "feature" {
		t.Fatal(repo, err)
	}
	for _, action := range []string{"Open worktree", "New worktree", "Remove worktree"} {
		dir, err := c.Worktree(t.Context(), "dev", repo, action, "feature")
		if err != nil || action != "Remove worktree" && dir != "/feature" {
			t.Fatal(action, dir, err)
		}
	}
	repo.Linked = false
	if _, err = c.Worktree(t.Context(), "dev", repo, "Remove worktree", ""); err == nil {
		t.Fatal("accepted main worktree removal")
	}
}

func TestSidebarFocus(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	sidebarFixture(a)
	a.side.Folded = map[string]bool{"machine/": true, "space//s1": true, "repo///repo/.git": true, "space//s3": true, "idle": true}
	roots, _ := a.spaceTree("", 0)
	a.reveal(roots[0].children[0], roots[0], "t5")
	if len(a.side.Folded) != 1 || !a.side.Folded["idle"] {
		t.Fatal(a.side.Folded)
	}
	a.fold("space//s3")
	a.reveal(roots[0].children[0], roots[0], "t5")
	if !a.side.Folded["space//s3"] {
		t.Fatal("manual fold discarded")
	}
}
