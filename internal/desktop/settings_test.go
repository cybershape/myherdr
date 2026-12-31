package desktop

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestAppearanceSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	v := ui.NewTester(a.view, 650, 400)
	defer v.Close()
	defer a.shutdown()
	choose := func(label, action string, want mygo.ThemeSource) {
		t.Helper()
		v.KeyPress(ui.Cmd, ui.KeyComma)
		for _, button := range []string{label, action} {
			if err := v.Click(button); err != nil {
				t.Fatal(err, v.Texts())
			}
		}
		saved, err := config.Load()
		if err != nil || saved.Theme != string(want) || a.theme.Peek() != want || a.settingsOpen.Peek() {
			t.Fatalf("want %s, got %s, saved %s: %v", want, a.theme.Peek(), saved.Theme, err)
		}
	}
	choose("浅色", "取消", mygo.ThemeSystem)
	choose("深色", "保存", mygo.ThemeDark)
	choose("跟随系统", "保存", mygo.ThemeSystem)
	choose("浅色", "保存", mygo.ThemeLight)
	choose("恢复默认", "保存", mygo.ThemeSystem)
}

func TestWindowThemeChange(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(config.Config{HC: exe, Fonts: config.DefaultFonts()})
	v := ui.NewTester(a.view, 850, 480)
	defer v.Close()
	defer a.shutdown()
	v.SetDark(true)
	a.open(core.Session{Address: "theme"})
	pane := a.active.Peek()
	deadline := time.Now().Add(6 * time.Second)
	for !strings.Contains(pane.term.Text(), "#10141b #e1e8f2") {
		v.Frame()
		if time.Now().After(deadline) {
			t.Fatalf("attach colors: %q", pane.term.Text())
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, dark := range []bool{true, false, true} {
		v.SetDark(dark)
		v.Frame()
		img := v.Image()
		for _, x := range []int{20, 345, 620} {
			r, _, _, _ := img.At(x, 300).RGBA()
			if (r < 0x8000) != dark {
				t.Fatalf("dark=%t, x=%d, color=%v", dark, x, img.At(x, 300))
			}
		}
		if !dark {
			for _, x := range []int{345, 620} {
				r, g, b, _ := img.At(x, 300).RGBA()
				if r != 0xf7f7 || g != 0xf7f7 || b != 0xf7f7 {
					t.Fatalf("Alabaster Light background at x=%d: %v", x, img.At(x, 300))
				}
			}
		}
		if a.active.Peek() != pane || pane.disconnected {
			t.Fatal("appearance change disrupted session")
		}
	}
}

func TestFontSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	v := ui.NewTesterWith(a.view, 650, 400, ui.TesterOptions{Dark: true})
	defer v.Close()
	defer a.shutdown()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatalf("%v %v", err, v.Texts())
		}
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("增大界面字体")
	click("界面字重")
	v.KeyPress(0, ui.KeyDown)
	v.KeyPress(0, ui.KeyEnter)
	click("取消")
	if a.fonts.Peek() != cfg.Fonts {
		t.Fatal("cancel applied fonts")
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("增大界面字体")
	click("减小终端字体")
	var regular, mono string
	for _, f := range ui.FontFamilies() {
		if f.Monospaced && mono == "" {
			mono = f.Name
		}
		if !f.Monospaced && regular == "" {
			regular = f.Name
		}
	}
	choose := func(label, name string) {
		if name == "" {
			return
		}
		click(label)
		v.Type(name)
		v.KeyPress(0, ui.KeyEnter)
	}
	choose("界面字体", regular)
	choose("终端字体", mono)
	choose("终端回退字体", regular)
	click("界面字重")
	v.KeyPress(0, ui.KeyUp)
	v.KeyPress(0, ui.KeyEnter)
	click("终端字重")
	v.KeyPress(0, ui.KeyDown)
	v.KeyPress(0, ui.KeyEnter)
	if a.fonts.Peek() != cfg.Fonts {
		t.Fatal("preview applied settings before save")
	}
	click("保存")
	got, err := config.Load()
	if err != nil || got.UIFamily != regular || got.TerminalFamily != mono || got.TerminalFallback != regular || got.UISize != 14 || got.TerminalSize != 13 || got.UIWeight != 300 || got.TerminalWeight != 500 || got.Fonts != a.fonts.Peek() {
		t.Fatal(got, err)
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("恢复默认")
	click("保存")
	got, err = config.Load()
	if err != nil || got.Fonts != cfg.Fonts {
		t.Fatal(got, err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("增大终端字体")
	click("保存")
	if !a.settingsOpen.Peek() || a.fonts.Peek() != cfg.Fonts {
		t.Fatal("failed save changed fonts or dismissed dialog")
	}
	click("取消")
}

func TestHCSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(home, "test hc")); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	v := ui.NewTesterWith(a.view, 650, 400, ui.TesterOptions{Dark: true})
	defer v.Close()
	defer a.shutdown()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatalf("%v %v", err, v.Texts())
		}
	}
	a.refresh()
	initial := a.watchCtx
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("hc 路径")
	v.Type("~/missing")
	click("保存")
	if !a.settingsOpen.Peek() || initial.Err() != nil || a.client.HC != "" {
		t.Fatal("invalid path changed connection")
	}
	click("自动检测")
	click("hc 路径")
	v.Type("~/test hc")
	click("保存")
	got, err := config.Load()
	if err != nil || got.HC != "~/test hc" || a.client.HC != got.HC || initial.Err() == nil || a.settingsOpen.Peek() {
		t.Fatal(got, err, v.Texts())
	}
	deadline := time.Now().Add(8 * time.Second)
	for a.refreshing || a.terminalRevision == 0 {
		if time.Now().After(deadline) {
			t.Fatal("did not reconnect", a.listErr, v.Texts())
		}
		time.Sleep(10 * time.Millisecond)
		v.Frame()
	}
	if a.listErr != "" || !v.HasText("本地开发") {
		t.Fatal(a.listErr, v.Texts())
	}
	local := filepath.Join(home, ".local", "bin", "hc")
	if err := os.MkdirAll(filepath.Dir(local), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, local); err != nil {
		t.Fatal(err)
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("自动检测")
	click("取消")
	if a.client.HC != got.HC {
		t.Fatal("cancel changed hc")
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("自动检测")
	click("保存")
	got, err = config.Load()
	if err != nil || got.HC != "" || a.client.HC != "" {
		t.Fatal(got, err)
	}
}

func TestFontWeightsRedrawIndependently(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	defer a.shutdown()
	conn, peer := net.Pipe()
	defer peer.Close()
	term, err := terminal.New(terminal.Options{Conn: conn, Font: terminalFont(cfg.Fonts)})
	if err != nil {
		t.Fatal(err)
	}
	a.panes["test"] = &terminalPane{term: term}
	view := ui.NewTester(func() {
		ui.Column().Style(a.uiFont()).Children(func() { ui.Text("MyHerdr 0123") })
	}, 240, 48)
	defer view.Close()
	console := ui.NewTester(func() { terminal.View(term).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 320, 80)
	defer console.Close()
	term.Feed([]byte("\x1b[?25lMyHerdr 0123"))
	console.Frame()
	beforeUI, beforeTerm := view.Image(), console.Image()
	cfg.UIWeight = 700
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	console.Frame()
	boldUI := view.Image()
	if bytes.Equal(beforeUI.Pix, boldUI.Pix) || !bytes.Equal(beforeTerm.Pix, console.Image().Pix) {
		t.Fatal("UI weight should only change UI glyphs")
	}
	cfg.TerminalWeight = 700
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	console.Frame()
	if !bytes.Equal(boldUI.Pix, view.Image().Pix) || bytes.Equal(beforeTerm.Pix, console.Image().Pix) {
		t.Fatal("terminal weight should only change terminal glyphs")
	}
}

func TestTerminalFallback(t *testing.T) {
	if got := terminalFamily("", "Songti SC"); got != "monospace, Songti SC" {
		t.Fatal(got)
	}
	if got := terminalFamily("Menlo", "Menlo"); got != "Menlo" {
		t.Fatal(got)
	}
	available := map[string]bool{}
	for _, f := range ui.FontFamilies() {
		available[f.Name] = true
	}
	if !available["PingFang SC"] || !available["Songti SC"] {
		t.Skip("requires PingFang SC and Songti SC")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.TerminalFallback = "PingFang SC"
	a := newApp(cfg)
	defer a.shutdown()
	conn, peer := net.Pipe()
	defer peer.Close()
	term, err := terminal.New(terminal.Options{Conn: conn, Font: terminalFont(cfg.Fonts)})
	if err != nil {
		t.Fatal(err)
	}
	a.panes["test"] = &terminalPane{term: term}
	v := ui.NewTester(func() { terminal.View(term).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 320, 80)
	defer v.Close()
	term.Feed([]byte("\x1b[?25l中文回退"))
	v.Frame()
	before := v.Image()
	cols, rows := term.Size()
	cfg.TerminalFallback = "Songti SC"
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if bytes.Equal(before.Pix, v.Image().Pix) {
		t.Fatal("fallback change did not redraw Chinese glyphs")
	}
	if c, r := term.Size(); c != cols || r != rows {
		t.Fatal("fallback changed grid size")
	}
}
