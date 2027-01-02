package desktop

import (
	"image"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/loading"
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
		if err := a.saveSettings(fonts, cfg.HC, "system", cfg.TerminalTheme, cfg.TerminalNotifications, a.sounds); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		ref := ui.NewTester(func() {
			ui.Column().Style(s.Align(s.Start), s.Font(fonts.UIFamily), s.FontSize(fonts.UISize)).Children(func() {
				ui.Text("myherdr")
				ui.Text("2").Label("↑2")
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

func TestSidebarTooltips(t *testing.T) {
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
	const text = "重构左侧栏\n检查交互\n\nDirectory    /repo\nTerminal    t1"
	if got := a.details(*item); got != text {
		t.Fatalf("unexpected tooltip %q", got)
	}
	v := ui.NewTester(a.view, 1060, 920)
	defer v.Close()
	custom := cfg.Fonts
	custom.UIFamily, custom.UISize, custom.UIWeight = "monospace", 17, 700
	for _, fonts := range []config.Fonts{cfg.Fonts, custom, cfg.Fonts} {
		v.MoveTo(ui.Point{X: 800, Y: 600})
		if err := a.saveSettings(fonts, cfg.HC, "system", cfg.TerminalTheme, cfg.TerminalNotifications, a.sounds); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		ref := ui.NewTester(func() {
			ui.Column().Style(s.Align(s.Start), s.Font(fonts.UIFamily), s.FontSize(fonts.UISize), s.FontWeight(s.Weight(fonts.UIWeight))).Children(func() {
				ui.Text("/repo")
				ui.Text(text)
			})
		}, 304, 400)
		for _, tip := range []struct{ target, text string }{{"This computer / myherdr", "/repo"}, {"t1", text}} {
			bounds, ok := v.Find(tip.target)
			if !ok {
				t.Fatalf("missing target %q", tip.target)
			}
			point := bounds.Center()
			var start time.Time
			for step := range 3 {
				point.X = bounds.Center().X + float32(step)
				start = v.Now()
				v.MoveTo(point)
				frame := v.Now().Sub(start)
				v.Advance(100*time.Millisecond - 3*frame)
				if _, ok := v.Find(tip.text); ok {
					t.Fatalf("%s tooltip appeared early after %v at %v", tip.target, v.Now().Sub(start), point)
				}
			}
			v.MoveTo(point)
			got, ok := v.Find(tip.text)
			want, found := ref.Find(tip.text)
			if !ok || !found || math.Abs(float64(got.W-want.W)) > 0.01 || math.Abs(float64(got.H-want.H)) > 0.01 {
				t.Fatalf("%s tooltip at %v: got %v, expected %v for %+v", tip.target, v.Now().Sub(start), got, want, fonts)
			}
		}
		ref.Close()
	}

	bounds, _ := v.Find("This computer / myherdr")
	point := bounds.Center()
	v.MoveTo(point)
	v.Advance(40 * time.Millisecond)
	point.Y++
	v.MoveTo(point)
	v.Advance(20 * time.Millisecond)
	v.MoveTo(ui.Point{X: 800, Y: 600})
	v.Advance(150 * time.Millisecond)
	if _, ok := v.Find("/repo"); ok {
		t.Fatal("tooltip appeared after leaving the row")
	}
}

func TestSidebarDivider(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	v := ui.NewTester(a.view, 800, 400)
	defer v.Close()
	for _, theme := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		v.SetDark(theme.Dark)
		v.Frame()
		img := v.Image()
		for x, want := range map[int]s.Color{defaultSidebarWidth - 2: chrome, defaultSidebarWidth - 1: sideDivider, defaultSidebarWidth: terminalBackground} {
			pixel := img.RGBAAt(x, 380)
			if got := s.RGB(pixel.R, pixel.G, pixel.B); got != theme.Resolve(want) {
				t.Fatalf("dark=%v x=%d: got %v, want %v", theme.Dark, x, got, theme.Resolve(want))
			}
		}
	}
	v.KeyPress(ui.Cmd, ui.KeyB)
	v.Frame()
	if img := v.Image(); img.RGBAAt(defaultSidebarWidth-1, 380) != img.RGBAAt(0, 380) {
		t.Fatal("divider still visible with sidebar hidden")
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
		row, ok := v.Find("This computer / myherdr")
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
		space, tab, child := bounds("This computer / myherdr"), bounds("t1"), bounds("t6")
		avatar := bounds("Fold This computer / myherdr")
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

func TestSidebarStatusAnimations(t *testing.T) {
	for _, name := range []string{"working", "blocked"} {
		t.Run(name, func(t *testing.T) {
			for _, dark := range []bool{false, true} {
				for _, reduced := range []bool{false, true} {
					state := ui.NewSignal(name)
					opts := ui.TesterOptions{Now: time.UnixMilli(100), Dark: dark, ReduceMotion: reduced}
					view := func() { ui.Dynamic(func() { sidebarLayout{unit: 1}.statusMark(state.Get(), 0) }) }
					v := ui.NewTesterWith(view, 32, 32, opts)
					defer v.Close()
					frame := v.Image()
					first := frame.Pix
					bg := frame.RGBAAt(31, 31)
					var tint int
					for i := 0; i < len(first); i += 4 {
						tint += (int(first[i+2]) - int(bg.B)) - (int(first[i]) - int(bg.R))
					}
					if name == "working" && tint <= 0 || name == "blocked" && tint >= 0 {
						t.Fatalf("unexpected blue-red balance %d in dark=%t", tint, dark)
					}
					if name == "working" {
						comet := ui.NewTesterWith(func() {
							loading.Comet(loading.Options{Size: 16, Color: sideBlue})
						}, 32, 32, opts)
						defer comet.Close()
						if !slices.Equal(first, comet.Image().Pix) {
							t.Fatal("working marker should match MyGo Comet")
						}
					} else {
						dots := ui.NewTesterWith(func() {
							loading.BouncingDots(loading.Options{Size: 16, Color: sideRed, FrameRate: 30})
						}, 32, 32, opts)
						defer dots.Close()
						if !slices.Equal(first, dots.Image().Pix) {
							t.Fatal("blocked marker should match MyGo BouncingDots")
						}
					}
					v.Advance(300 * time.Millisecond)
					if slices.Equal(first, v.Image().Pix) != reduced {
						t.Fatalf("unexpected motion with reduced motion %t", reduced)
					}
					state.Set("idle")
					v.Frame()
					idle := v.Image().Pix
					v.Advance(300 * time.Millisecond)
					if slices.Equal(first, idle) || !slices.Equal(idle, v.Image().Pix) {
						t.Fatal("idle marker should replace the animation and stay still")
					}
				}
			}
		})
	}
}

func TestSidebarWorkingRotation(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	a.inventory.Terminals = []core.Session{{Address: "first"}, {Address: "second"}}
	first, second := &a.inventory.Terminals[0], &a.inventory.Terminals[1]
	first.Status.State = "working"
	a.updateSidebar()
	initial := a.side.Times[first.Address]
	if initial.Spinner != spinnerComet {
		t.Fatal("first task should start with Comet")
	}
	for i, want := range []uint8{
		spinnerLoop, spinnerBlocks, spinnerEclipse, spinnerAtom, spinnerWave,
		spinnerTrace, spinnerRadar, spinnerSlide, spinnerComet,
	} {
		second.Status.State = []string{"idle", "done", "blocked", ""}[i%4]
		a.updateSidebar()
		second.Status.State = "working"
		a.updateSidebar()
		second.Status.Title = "updated"
		a.updateSidebar()
		if got := a.side.Times[second.Address].Spinner; got != want {
			t.Fatalf("run %d got spinner %d, want %d", i, got, want)
		}
		if a.side.Times[first.Address] != initial {
			t.Fatal("another task starting should not change a running task")
		}
	}
	a.updateSession("finished", "second", core.Session{})
	a.updateSession("created", "second", core.Session{Status: core.ProgramStatus{State: "working"}})
	a.updateSidebar()
	if a.side.Times["second"].Spinner != spinnerLoop {
		t.Fatal("reusing a finished terminal should advance the spinner")
	}
}

func TestSidebarWorkingGroup(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	a.inventory.Terminals = []core.Session{
		{Address: "parent", Status: core.ProgramStatus{State: "idle"}},
		{Address: "child", Parent: "parent", Status: core.ProgramStatus{State: "working"}},
	}
	since := time.Now().Add(-time.Hour)
	a.side.Times["child"] = agentTime{State: "working", Since: since}
	a.side.LastSpinner = spinnerComet
	a.updateSidebar()
	if a.side.Times["child"].Since != since {
		t.Fatal("assigning a spinner to an existing task should preserve its start time")
	}
	g := spaceGroup{terminals: a.inventory.Terminals, tabs: []core.SpaceTab{{Terminals: []string{"parent"}}}}
	row := a.spaceTabs(g)[0]
	if row.spinner != spinnerLoop || row.children[0].spinner != row.spinner {
		t.Fatal("parent should show the running child's spinner")
	}
}

func TestSidebarWorkingSpinners(t *testing.T) {
	for spinner, render := range map[uint8]func(...loading.Options) ui.Element{
		spinnerComet: loading.Comet, spinnerLoop: nil, spinnerBlocks: loading.Blocks,
		spinnerEclipse: loading.Eclipse, spinnerAtom: loading.Atom, spinnerWave: loading.Wave,
		spinnerTrace: loading.Trace, spinnerRadar: loading.Radar, spinnerSlide: loading.Slide,
	} {
		for _, reduced := range []bool{false, true} {
			opts := ui.TesterOptions{Now: time.UnixMilli(100), ReduceMotion: reduced}
			v := ui.NewTesterWith(func() { sidebarLayout{unit: 1}.statusMark("working", spinner) }, 32, 32, opts)
			defer v.Close()
			first := v.Image().Pix
			v.Advance(6 * time.Second)
			if render != nil {
				size := float32(16)
				if spinner == spinnerBlocks || spinner == spinnerWave {
					size = 14.4
				}
				want := ui.NewTesterWith(func() { render(loading.Options{Size: size, Color: sideBlue, FrameRate: 30}) }, 32, 32, opts)
				defer want.Close()
				want.Advance(6 * time.Second)
				if !slices.Equal(v.Image().Pix, want.Image().Pix) {
					t.Fatalf("spinner %d should stay on the same animation", spinner)
				}
			} else if slices.Equal(first, v.Image().Pix) != reduced {
				t.Fatalf("unexpected Loop motion with reduced motion %t", reduced)
			}
		}
	}
}

func TestSidebarLoop(t *testing.T) {
	render := func(ms int64) *image.RGBA {
		v := ui.NewTesterWith(func() {
			sidebarLayout{unit: 3}.statusMark("working", spinnerLoop)
		}, 48, 48, ui.TesterOptions{Now: time.UnixMilli(ms)})
		defer v.Close()
		return v.Image()
	}
	blue := func(frame *image.RGBA, x, y int) int {
		c := frame.RGBAAt(x, y)
		return int(c.B) - int(c.R)
	}
	start, mid := render(0), render(800)
	peak := blue(start, 4, 24)
	if peak <= 0 || blue(mid, 43, 24) < peak-3 {
		t.Fatal("Loop should highlight the left arc first and the right arc after 800 ms")
	}
	for _, track := range []int{blue(start, 12, 32), blue(start, 43, 24), blue(mid, 4, 24)} {
		if math.Abs(float64(track)/float64(peak)-0.2) > 0.03 {
			t.Fatalf("expected a 20%% track, got blue intensity %d of %d", track, peak)
		}
	}
	wrap := render(1360)
	if blue(wrap, 35, 32) < peak-3 || blue(wrap, 12, 15) < peak-3 {
		t.Fatal("Loop should keep both ends of the highlight when crossing the path origin")
	}
	if !slices.Equal(start.Pix, render(1600).Pix) {
		t.Fatal("Loop should repeat after 1600 ms")
	}
}

func TestSidebarPulse(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, reduced := range []bool{false, true} {
			state := ui.NewSignal("done")
			opts := ui.TesterOptions{Now: time.UnixMilli(100), Dark: dark, ReduceMotion: reduced}
			v := ui.NewTesterWith(func() {
				ui.Dynamic(func() { sidebarLayout{unit: 1}.statusMark(state.Get(), 0) })
			}, 32, 32, opts)
			defer v.Close()
			start := v.Image().Pix
			pulse := ui.NewTesterWith(func() {
				loading.Pulse(loading.Options{Size: 16, Color: sideGreen})
			}, 32, 32, opts)
			defer pulse.Close()
			if !slices.Equal(start, pulse.Image().Pix) {
				t.Fatal("done marker should match MyGo Pulse")
			}
			v.Advance(600 * time.Millisecond)
			peak := v.Image()
			if slices.Equal(start, peak.Pix) != reduced {
				t.Fatalf("unexpected pulse motion with reduced motion %t", reduced)
			}
			r, ok := v.Find("done")
			if !ok {
				t.Fatal("missing done marker")
			}
			c := peak.RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
			if c.G <= c.R || c.G <= c.B {
				t.Fatalf("expected green pulse in dark=%t, got %v", dark, c)
			}
			state.Set("idle")
			v.Frame()
			idle := v.Image().Pix
			v.Advance(600 * time.Millisecond)
			if slices.Equal(start, idle) || !slices.Equal(idle, v.Image().Pix) {
				t.Fatal("idle marker should replace the pulse and stay still")
			}
		}
	}
}

func TestSidebarTitleGap(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	sidebarFixture(a)
	const title = "调整侧栏里长标题的省略号与右边时间标签之间的距离"
	a.inventory.Terminals[3].Status.Title = title
	v := ui.NewTester(a.view, 1060, 920)
	defer v.Close()
	for _, minutes := range []int{9, 14} {
		stamp := a.side.Times["t4"]
		stamp.Since = time.Now().Add(-time.Duration(minutes) * time.Minute)
		a.side.Times["t4"] = stamp
		a.changed()
		v.Frame()
		text, ok := v.Find(title)
		value, _ := age(stamp.Since)
		elapsed, found := v.Find(value)
		if !ok || !found || text.Y != elapsed.Y {
			t.Fatalf("missing title or time on same row: %v, %v", text, elapsed)
		}
		img := v.Image()
		left := int(math.Round(float64(text.X)))
		nearLeft := false
		for y := int(text.Y); y < int(text.Y+text.H); y++ {
			for x := left; x < left+3; x++ {
				if img.RGBAAt(x, y) != img.RGBAAt(left-2, y) {
					nearLeft = true
				}
			}
		}
		if !nearLeft {
			t.Errorf("%s minutes: truncated title is not left aligned", value)
		}
		if gap := elapsed.X - text.X - text.W; math.Abs(float64(gap-4)) > 0.5 {
			t.Errorf("%s minutes: title gap %g, want 4", value, gap)
		}
	}
}

func TestSidebarExpandedSectionSpacing(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	sidebarFixture(a)
	a.side.Folded["idle"], a.side.Folded["away"] = true, true
	v := ui.NewTesterWith(a.view, 1060, 920, ui.TesterOptions{Dark: true})
	defer v.Close()
	for title, machine := range map[string]string{"Idle machines": "builder", "Unreachable machines": "staging"} {
		if err := v.Click(title); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		img := v.Image()
		head, ok := v.Find(title)
		first, found := v.Find(machine)
		if !ok || !found {
			t.Fatalf("missing %s or %s", title, machine)
		}
		x, y := int(head.X+head.W/2), int(head.Y)
		bg := img.RGBAAt(x, y)
		top := y
		for top > 0 && img.RGBAAt(x, top-1) == bg {
			top--
		}
		if y-top != 4 || first.Y-head.Y-head.H != 4 {
			t.Errorf("%s: header margins %d and %g, want 4 each", title, y-top, first.Y-head.Y-head.H)
		}
	}
}

func TestSidebarFoldedSectionCenter(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	sidebarFixture(a)
	a.side.Folded["idle"], a.side.Folded["away"] = true, true
	v := ui.NewTesterWith(a.view, 1060, 920, ui.TesterOptions{Dark: true})
	defer v.Close()
	img := v.Image()
	for _, title := range []string{"Idle machines", "Unreachable machines"} {
		head, found := v.Find(title)
		text, ok := v.Find(strings.ToUpper(title))
		if !ok || !found {
			t.Fatalf("missing %s", title)
		}
		x, y := int(text.X)-2, int(text.Y+text.H/2)
		bg := img.RGBAAt(x, y)
		top, bottom := y, y
		for top > 0 && img.RGBAAt(x, top-1) == bg {
			top--
		}
		for bottom < img.Bounds().Max.Y && img.RGBAAt(x, bottom) == bg {
			bottom++
		}
		if above, below := int(head.Y)-top, bottom-int(head.Y+head.H); above != 4 || below != 4 {
			t.Errorf("%s: folded header margins %d and %d, want 4 each", title, above, below)
		}
		ink := image.Rectangle{}
		for row := top; row < bottom; row++ {
			for col := int(text.X); col < int(text.X+text.W); col++ {
				if img.RGBAAt(col, row) != bg {
					ink = ink.Union(image.Rect(col, row, col+1, row+1))
				}
			}
		}
		if ink.Empty() || math.Abs(float64(ink.Min.Y+ink.Max.Y-top-bottom)) > 2 {
			t.Errorf("%s: text %v not centered in background %d..%d", title, ink, top, bottom)
		}
	}
}

func TestMachineRuleGap(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	sidebarFixture(a)
	v := ui.NewTester(a.view, 1060, 920)
	defer v.Close()
	gaps := func(img *image.RGBA, name string, scale float32) (int, int) {
		t.Helper()
		bounds, ok := v.Find(name)
		if !ok {
			t.Fatalf("missing %s", name)
		}
		x, y := int(bounds.X*scale), int((bounds.Y+bounds.H/2)*scale)
		bg := img.RGBAAt(x-1, y)
		blank := func(col int) bool {
			for row := int(bounds.Y * scale); row < int((bounds.Y+bounds.H)*scale); row++ {
				if img.RGBAAt(col, row) != bg {
					return false
				}
			}
			return true
		}
		end := x
		for end > 0 && blank(end-1) {
			end--
		}
		start := end
		for start > 0 && !blank(start-1) {
			start--
		}
		text := start
		for text > 0 && blank(text-1) {
			text--
		}
		icon := x
		for icon < int((bounds.X+bounds.W)*scale) && blank(icon) {
			icon++
		}
		return start - text, icon - end
	}
	img := v.Image()
	for _, name := range []string{"New space here This computer", "New space here dev", "Idle machines count", "Unreachable machines count"} {
		if _, right := gaps(img, name, 1); right != 4 {
			t.Errorf("%s: right gap = %d, want 4", name, right)
		}
	}
	fonts := a.fonts.Peek()
	fonts.UIFamily, fonts.UISize = "monospace", 14
	a.fonts.Set(fonts)
	v.SetScale(2)
	v.Frame()
	img = v.Image()
	for _, name := range []string{"New space here This computer", "New space here dev"} {
		left, right := gaps(img, name, 2)
		if left == 0 || math.Abs(float64(left-right)) > 1 {
			t.Errorf("%s: unbalanced rule gaps %d and %d", name, left, right)
		}
	}
}

func TestSidebarSpaceTabCount(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	sidebarFixture(a)
	main := location{"", "/repo"}
	repo := a.repos[main]
	repo.Ahead = 0
	a.repos[main] = repo
	v := ui.NewTester(a.view, 1060, 1200)
	defer v.Close()
	v.Frame()
	check := func(folded bool) {
		t.Helper()
		texts := v.Texts()
		if slices.Contains(texts, "2") != folded || slices.Contains(texts, "6") || slices.Contains(texts, "air | zsh") == folded {
			t.Fatalf("folded=%v: %v", folded, texts)
		}
	}
	check(false)
	for _, folded := range []bool{true, false} {
		if err := v.Click("Fold This computer / myherdr"); err != nil {
			t.Fatal(err)
		}
		check(folded)
	}
}

func TestSidebarTailColumns(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	sidebarFixture(a)
	a.inventory.Spaces[""] = append(a.inventory.Spaces[""], core.Space{ID: "empty", Name: "Empty"})
	feature := location{"", "/feature"}
	repo := a.repos[feature]
	repo.Behind = 1
	a.repos[feature] = repo
	for addr, elapsed := range map[string]time.Duration{"t1": 2 * time.Hour, "t4": 72 * time.Hour, "t5": 14 * time.Minute} {
		stamp := a.side.Times[addr]
		stamp.Since = time.Now().Add(-elapsed)
		a.side.Times[addr] = stamp
	}
	v := ui.NewTester(a.view, 1060, 1200)
	defer v.Close()
	center := func(label string) float32 {
		t.Helper()
		r, ok := v.Find(label)
		if !ok {
			t.Fatalf("missing %q in %v", label, v.Texts())
		}
		return r.X + r.W/2
	}
	for _, tc := range []struct{ size, width float32 }{
		{13, 340}, {config.MinUISize, 340}, {config.MaxUISize, 340}, {config.MaxUISize, 200},
	} {
		if tc.width != a.side.Width {
			v.PressButton(ui.Point{X: 340, Y: 250}, 0, 1)
			v.MoveTo(ui.Point{X: tc.width, Y: 250})
			v.ReleaseButton(ui.Point{X: tc.width, Y: 250}, 0)
		}
		fonts := a.fonts.Peek()
		fonts.UISize = tc.size
		a.fonts.Set(fonts)
		v.Frame()
		if a.side.Width != tc.width {
			t.Fatalf("sidebar width %g, want %g", a.side.Width, tc.width)
		}
		minutes, ok := v.Find("14")
		short, found := v.Find("<1")
		if !ok || !found || math.Abs(float64(minutes.X+minutes.W-short.X-short.W)) > 1 {
			t.Fatalf("size %g width %g: duration values not right aligned: %v, %v", tc.size, tc.width, minutes, short)
		}
		if gap := center("idle") - center("h"); math.Abs(float64(gap-18*tc.size/13)) > 1 {
			t.Errorf("size %g width %g: unit to status spacing %g", tc.size, tc.width, gap)
		}
		for _, labels := range [][]string{
			{"h", "m", "d", "New space here This computer", "New space here dev", "Idle machines count", "Unreachable machines count"},
			{"idle", "blocked", "working", "done", "0", "↑2", "↓1"},
		} {
			want := center(labels[0])
			for _, label := range labels[1:] {
				if got := center(label); math.Abs(float64(got-want)) > 1 {
					t.Errorf("size %g width %g: %q center %g, want %g like %q", tc.size, tc.width, label, got, want, labels[0])
				}
			}
		}
		if err := v.Click("Fold This computer / myherdr"); err != nil {
			t.Fatal(err)
		}
		if gap := center("0") - center("↑2"); math.Abs(float64(gap-18*tc.size/13)) > 1 {
			t.Errorf("size %g width %g: folded Git to count spacing %g", tc.size, tc.width, gap)
		}
		if err := v.Click("Fold This computer / myherdr"); err != nil {
			t.Fatal(err)
		}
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
	click("Fold This computer / myherdr")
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
	v.HoldModifiers(ui.Cmd)
	if _, ok := v.Find("cmd+1"); !ok {
		t.Fatal("missing agent badge while holding Cmd")
	}
	for _, mods := range []ui.Modifiers{0, ui.Alt} {
		v.HoldModifiers(mods)
		if _, ok := v.Find("cmd+1"); ok {
			t.Fatalf("unexpected agent badge with modifiers %v", mods)
		}
	}
	v.KeyPress(ui.Alt, ui.Key0)
	if _, ok := v.Find("cmd+1"); !ok {
		t.Fatal("missing agent badge after Alt+0")
	}
	if err := v.RightClick("This computer / dotfiles"); err != nil {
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
	first, _ := v.Find("This computer / myherdr")
	second, _ := v.Find("This computer / config")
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
	if value, unit := age(time.Now().Add(-time.Hour)); value != "1" || unit != "h" {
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
