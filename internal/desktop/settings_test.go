package desktop

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"runtime"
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

func TestAppearanceLayout(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.UIFamily = "monospace"
	a := newApp(cfg)
	defer a.shutdown()
	v := ui.NewTester(a.view, 650, 400)
	defer v.Close()
	v.KeyPress(ui.Cmd, ui.KeyComma)
	if err := v.Click("Appearance"); err != nil {
		t.Fatal(err)
	}
	theme, ok := v.Find("Theme")
	if !ok {
		t.Fatal("missing theme label")
	}
	previous := theme
	for _, label := range []string{"UI font", "Terminal font", "Fallback font", "Smoothing"} {
		r, found := v.Find(label)
		if !found || r.X != theme.X || r.H != theme.H || r.Y < previous.Y+previous.H {
			t.Fatalf("expected aligned single-line label for %s, got %v (theme %v)", label, r, theme)
		}
		previous = r
	}
}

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
		for _, button := range []string{"Appearance", label, action} {
			if err := v.Click(button); err != nil {
				t.Fatal(err, v.Texts())
			}
		}
		saved, err := config.Load()
		if err != nil || saved.Theme != string(want) || a.theme.Peek() != want || a.settingsOpen.Peek() {
			t.Fatalf("want %s, got %s, saved %s: %v", want, a.theme.Peek(), saved.Theme, err)
		}
	}
	choose("Light", "Cancel", mygo.ThemeSystem)
	choose("Dark", "Save", mygo.ThemeDark)
	choose("System", "Save", mygo.ThemeSystem)
	choose("Light", "Save", mygo.ThemeLight)
	choose("Restore Defaults", "Save", mygo.ThemeSystem)
	v.KeyPress(ui.Cmd, ui.KeyComma)
	general, ok := v.Find("General")
	appearance, okAppearance := v.Find("Appearance")
	machines, okMachines := v.Find("Machines")
	content, okContent := v.Find("hc path")
	if !ok || !okAppearance || !okMachines || !okContent || general.Y >= appearance.Y || appearance.Y >= machines.Y || appearance.X+appearance.W > content.X {
		t.Fatal("settings navigation should be on the left", general, appearance, machines, content)
	}
	for _, label := range []string{"Show terminal notifications", "Appearance", "Dark", "General", "Restore Defaults", "Save"} {
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	if a.terminalNotifications || a.theme.Peek() != mygo.ThemeDark {
		t.Fatal("restoring general settings changed the appearance draft")
	}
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
	click("Appearance")
	click("Increase UI font size")
	click("UI font weight")
	v.KeyPress(0, ui.KeyDown)
	v.KeyPress(0, ui.KeyEnter)
	click("Cancel")
	if a.fonts.Peek() != cfg.Fonts {
		t.Fatal("cancel applied fonts")
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Appearance")
	click("Increase UI font size")
	click("Decrease Terminal font size")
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
	choose("UI font", regular)
	choose("Terminal font", mono)
	choose("Fallback font", regular)
	click("UI font weight")
	click("300 Light")
	click("Terminal font weight")
	click("500 Medium")
	if a.fonts.Peek() != cfg.Fonts {
		t.Fatal("preview applied settings before save")
	}
	click("Save")
	got, err := config.Load()
	if err != nil || got.UIFamily != regular || got.TerminalFamily != mono || got.TerminalFallback != regular || got.UISize != 14 || got.TerminalSize != 13 || got.UIWeight != 300 || got.TerminalWeight != 500 || got.Fonts != a.fonts.Peek() {
		t.Fatal(got, err)
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Appearance")
	click("Restore Defaults")
	click("Save")
	got, err = config.Load()
	if err != nil || got.Fonts != cfg.Fonts {
		t.Fatal(got, err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Appearance")
	click("Increase Terminal font size")
	click("Save")
	if !a.settingsOpen.Peek() || a.fonts.Peek() != cfg.Fonts {
		t.Fatal("failed save changed fonts or dismissed dialog")
	}
	click("Cancel")
}

func TestTerminalSmoothing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	defer a.shutdown()
	v := ui.NewTester(a.view, 650, 400)
	defer v.Close()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Appearance")
	click("Thicken")
	click("Cancel")
	if a.fonts.Peek() != cfg.Fonts {
		t.Fatal("cancel applied smoothing")
	}
	for _, tc := range []struct {
		choice               string
		antialiased, thicken bool
	}{
		{"Antialiased", true, false},
		{"Thicken", false, true},
		{"Default", false, false},
		{"Thicken", false, true},
		{"Restore Defaults", false, false},
	} {
		v.KeyPress(ui.Cmd, ui.KeyComma)
		click("Appearance")
		click(tc.choice)
		click("Save")
		v.KeyPress(ui.Cmd, ui.KeyComma)
		click("Appearance")
		click("Save")
		got, err := config.Load()
		font := terminalFont(got.Fonts)
		if err != nil || got.Fonts != a.fonts.Peek() || font.Antialiased != tc.antialiased || font.Thicken != tc.thicken {
			t.Fatal(tc.choice, got, err)
		}
	}
}

func TestCustomFontWeights(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	defer a.shutdown()
	v := ui.NewTester(a.view, 650, 400)
	defer v.Close()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Appearance")
	click("UI font weight")
	v.Type("453")
	click("Terminal font weight")
	v.Type("625")
	click("Save")
	got, err := config.Load()
	if err != nil || got.UIWeight != 453 || got.TerminalWeight != 625 || got.Fonts != a.fonts.Peek() || a.settingsOpen.Peek() {
		t.Fatal(got, err, v.Texts())
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Appearance")
	click("Save")
	if a.fonts.Peek() != got.Fonts || a.settingsOpen.Peek() {
		t.Fatal("reopening settings changed custom weights")
	}
	for _, value := range []string{"99", "901", "450.5", "450 invalid", ""} {
		v.KeyPress(ui.Cmd, ui.KeyComma)
		click("Appearance")
		click("Terminal font weight")
		v.KeyPress(0, ui.KeyBackspace)
		v.Type(value)
		click("Save")
		if !a.settingsOpen.Peek() || !v.HasText("Enter a whole number") || a.fonts.Peek() != got.Fonts {
			t.Fatal(value, a.fonts.Peek(), v.Texts())
		}
		click("Cancel")
	}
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
	click("hc path")
	v.Type("~/missing")
	click("Save")
	if !a.settingsOpen.Peek() || initial.Err() != nil || a.client.HC != "" {
		t.Fatal("invalid path changed connection")
	}
	click("Auto-detect")
	click("hc path")
	v.Type("~/test hc")
	click("Save")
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
	click("Auto-detect")
	click("Cancel")
	if a.client.HC != got.HC {
		t.Fatal("cancel changed hc")
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Auto-detect")
	click("Save")
	got, err = config.Load()
	if err != nil || got.HC != "" || a.client.HC != "" {
		t.Fatal(got, err)
	}
}

func TestFontsRedrawIndependently(t *testing.T) {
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
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalNotifications); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	console.Frame()
	boldUI := view.Image()
	if bytes.Equal(beforeUI.Pix, boldUI.Pix) || !bytes.Equal(beforeTerm.Pix, console.Image().Pix) {
		t.Fatal("UI weight should only change UI glyphs")
	}
	cfg.TerminalWeight = 700
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalNotifications); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	console.Frame()
	if !bytes.Equal(boldUI.Pix, view.Image().Pix) || bytes.Equal(beforeTerm.Pix, console.Image().Pix) {
		t.Fatal("terminal weight should only change terminal glyphs")
	}
	if runtime.GOOS != "darwin" {
		return
	}
	cfg.TerminalAntialiased = true
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalNotifications); err != nil {
		t.Fatal(err)
	}
	console.Frame()
	thin := console.Image()
	cfg.TerminalAntialiased, cfg.TerminalThicken = false, true
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalNotifications); err != nil {
		t.Fatal(err)
	}
	console.Frame()
	view.Frame()
	if bytes.Equal(thin.Pix, console.Image().Pix) || !bytes.Equal(boldUI.Pix, view.Image().Pix) {
		t.Fatal("smoothing should only change terminal glyphs")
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
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalNotifications); err != nil {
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
