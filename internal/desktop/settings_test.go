package desktop

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	for _, label := range []string{"Light theme", "Dark theme", "UI font", "Terminal font", "Fallback font", "Font features", "Smoothing"} {
		r, found := v.Find(label)
		if !found || r.X != theme.X || r.H != theme.H || r.Y < previous.Y+previous.H {
			t.Fatalf("expected aligned single-line label for %s, got %v (theme %v)", label, r, theme)
		}
		previous = r
	}
	save, ok := v.Find("Save")
	if !ok || previous.Y+previous.H > save.Y {
		t.Fatalf("smoothing %v overlaps settings footer %v", previous, save)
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

func checkAttachColors(t *testing.T, v *ui.Tester, pane *terminalPane, want string) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for !strings.Contains(pane.term.Text(), want) {
		v.Frame()
		if time.Now().After(deadline) {
			t.Fatalf("attach colors: %q, want %q", pane.term.Text(), want)
		}
		time.Sleep(10 * time.Millisecond)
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
	checkAttachColors(t, v, pane, "#10141b #e1e8f2")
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

func TestGhosttyThemes(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	_, dir, err := terminalThemeNames()
	if err != nil || dir != filepath.Join(root, "myherdr", "themes") {
		t.Fatal(dir, err)
	}
	if _, err := readTerminalTheme("Dracula"); err != nil {
		t.Fatal(err)
	}
	data := []byte("# custom\nbackground = #123456\nforeground = fedcba\ncursor-color = #112233\npalette = 2=#abcdef\nselection-background = #135790\n")
	if err := os.WriteFile(filepath.Join(dir, "Dracula"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0700); err != nil {
		t.Fatal(err)
	}
	names, _, err := terminalThemeNames()
	if err != nil || len(names) == 0 || names[0] != "Dracula" || slices.Contains(names[1:], "Dracula") || slices.Contains(names, "subdir") {
		t.Fatal("expected local theme first, without duplicates or directories", err)
	}
	colors, err := readTerminalTheme("Dracula")
	if err != nil || colors.Background != s.Hex("#123456") || colors.Foreground != s.Hex("#fedcba") || colors.Cursor != s.Hex("#112233") || colors.Palette[2] != s.Hex("#abcdef") || colors.Selection != s.Hex("#135790") {
		t.Fatal(colors, err)
	}
	themes, err := loadTerminalThemes(config.TerminalTheme{Dark: "Dracula"})
	if err != nil || themes.light != alabasterLight || *themes.dark != *colors {
		t.Fatal("setting the dark theme changed the default light theme", err)
	}
	themes, err = loadTerminalThemes(config.TerminalTheme{Light: "Dracula", Dark: "MyHerdr missing theme"})
	if err == nil || *themes.light != *colors || themes.dark != darkTerminal {
		t.Fatal("missing dark theme should only reset the dark colors", err)
	}
	for _, name := range []string{"../config.json", filepath.Join(dir, "Dracula"), "subdir"} {
		if _, err := readTerminalTheme(name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}

func TestTerminalThemeSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.HC, err = os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	defer a.shutdown()
	v := ui.NewTester(a.view, 650, 400)
	defer v.Close()
	a.open(core.Session{Address: "theme"})
	pane := a.active.Peek()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	open := func() {
		v.KeyPress(ui.Cmd, ui.KeyComma)
		click("Appearance")
	}
	open()
	click("Cancel")
	dir, err := config.ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	const day, night = "MyHerdr Day", "MyHerdr Night.ghostty"
	for file, data := range map[string]string{
		day:             "background = #fedcba\nforeground = #123456\n",
		night:           "background = #123456\nforeground = #fedcba\n",
		"Broken colors": "background = invalid",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	choose := func(label, name string) {
		click(label)
		v.Type(name)
		v.KeyPress(0, ui.KeyEnter)
	}
	open()
	choose("Dark theme", "Broken colors")
	click("Save")
	if !a.settingsOpen.Peek() || !v.HasText("Could not save") {
		t.Fatal(v.Texts())
	}
	click("Cancel")
	open()
	choose("Light theme", day)
	choose("Dark theme", night)
	checkColor := func(x, y int, want s.Color) {
		t.Helper()
		pixel := v.Image().RGBAAt(x, y)
		if pixel.R != want.R || pixel.G != want.G || pixel.B != want.B {
			t.Fatalf("expected %v at %d,%d, got %v", want, x, y, pixel)
		}
	}
	light, dark := s.Hex("#fedcba"), s.Hex("#123456")
	for label, want := range map[string]s.Color{"Light theme preview": light, "Dark theme preview": dark} {
		r, ok := v.Find(label)
		if !ok || r.H < 20 {
			t.Fatal("missing terminal preview", label, r)
		}
		checkColor(int(r.X+4), int(r.Y+r.H/2), want)
	}
	click("Cancel")
	saved, err := config.Load()
	if err != nil || saved.TerminalTheme != (config.TerminalTheme{}) || a.terminalTheme.Peek().names != (config.TerminalTheme{}) {
		t.Fatal("preview changed active settings", saved, err)
	}
	open()
	choose("Light theme", day)
	choose("Dark theme", night)
	click("Save")
	saved, err = config.Load()
	if err != nil || saved.TerminalTheme != (config.TerminalTheme{Light: day, Dark: night}) || saved.Theme != "system" || a.settingsOpen.Peek() {
		t.Fatal(saved, err, v.Texts())
	}
	for _, want := range []s.Color{light, dark, light} {
		v.SetDark(want == dark)
		v.Frame()
		checkColor(645, 300, want)
		checkColor(500, 300, want)
	}
	if a.active.Peek() != pane || pane.disconnected {
		t.Fatal("changing terminal theme disrupted session")
	}
	restarted := newApp(saved)
	defer restarted.shutdown()
	second := ui.NewTesterWith(restarted.view, 650, 400, ui.TesterOptions{Dark: true})
	defer second.Close()
	restarted.open(core.Session{Address: "theme"})
	checkAttachColors(t, second, restarted.active.Peek(), "#123456 #fedcba")
	open()
	click("Restore Defaults")
	click("Save")
	saved, err = config.Load()
	if err != nil || saved.TerminalTheme != (config.TerminalTheme{}) || a.terminalTheme.Peek().names != (config.TerminalTheme{}) {
		t.Fatal("did not restore default terminal theme", saved, err)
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
	click("Terminal font features")
	v.Type("bad")
	click("Save")
	if !a.settingsOpen.Peek() || !v.HasText("comma-separated font features") || a.fonts.Peek() != cfg.Fonts {
		t.Fatal("invalid features accepted", v.Texts())
	}
	click("Cancel")
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Appearance")
	click("Terminal font features")
	v.Type("-liga")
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
	click("Terminal font features")
	const features = "+ss01, -calt, cv05=2"
	v.Type(features)
	if a.fonts.Peek() != cfg.Fonts {
		t.Fatal("preview applied settings before save")
	}
	click("Save")
	got, err := config.Load()
	if err != nil || got.UIFamily != regular || got.TerminalFamily != mono || got.TerminalFallback != regular || got.UISize != 14 || got.TerminalSize != 13 || got.UIWeight != 300 || got.TerminalWeight != 500 || got.Fonts != a.fonts.Peek() {
		t.Fatal(got, err)
	}
	if got.TerminalFeatures != features || !slices.Equal(terminalFont(got.Fonts).Features, []string{"ss01", "calt=0", "cv05=2"}) {
		t.Fatal("incorrect font features", got.TerminalFeatures)
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Appearance")
	if !v.HasText(features) {
		t.Fatal("missing saved font features", v.Texts())
	}
	click("Restore Defaults")
	click("Save")
	got, err = config.Load()
	if err != nil || got.Fonts != cfg.Fonts || len(terminalFont(got.Fonts).Features) != 0 {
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
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalTheme, cfg.TerminalNotifications, a.sounds); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	console.Frame()
	boldUI := view.Image()
	if bytes.Equal(beforeUI.Pix, boldUI.Pix) || !bytes.Equal(beforeTerm.Pix, console.Image().Pix) {
		t.Fatal("UI weight should only change UI glyphs")
	}
	cfg.TerminalWeight = 700
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalTheme, cfg.TerminalNotifications, a.sounds); err != nil {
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
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalTheme, cfg.TerminalNotifications, a.sounds); err != nil {
		t.Fatal(err)
	}
	console.Frame()
	thin := console.Image()
	cfg.TerminalAntialiased, cfg.TerminalThicken = false, true
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalTheme, cfg.TerminalNotifications, a.sounds); err != nil {
		t.Fatal(err)
	}
	console.Frame()
	view.Frame()
	if bytes.Equal(thin.Pix, console.Image().Pix) || !bytes.Equal(boldUI.Pix, view.Image().Pix) {
		t.Fatal("smoothing should only change terminal glyphs")
	}
}

func TestTerminalFeatureRedraw(t *testing.T) {
	if !slices.ContainsFunc(ui.FontFamilies(), func(f ui.FontFamily) bool { return f.Name == "Hiragino Sans" }) {
		t.Skip("requires Hiragino Sans")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.TerminalFamily = "Hiragino Sans"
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
	term.Feed([]byte("\x1b[?25l0123 ABC"))
	v.Frame()
	before := v.Image()
	settings := ui.NewTester(a.view, 650, 400)
	defer settings.Close()
	settings.KeyPress(ui.Cmd, ui.KeyComma)
	for _, label := range []string{"Appearance", "Terminal font features"} {
		if err := settings.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	preview := func(label string) []byte {
		r, ok := settings.Find(label)
		if !ok {
			t.Fatal("missing preview", label)
		}
		img := settings.Image()
		var pixels []byte
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			pixels = append(pixels, img.Pix[img.PixOffset(int(r.X), y):img.PixOffset(int(r.X+r.W), y)]...)
		}
		return pixels
	}
	light, dark := preview("Light theme preview"), preview("Dark theme preview")
	settings.Type("+fwid")
	if bytes.Equal(light, preview("Light theme preview")) || bytes.Equal(dark, preview("Dark theme preview")) {
		t.Fatal("full-width forms did not update both previews")
	}
	v.Frame()
	if !bytes.Equal(before.Pix, v.Image().Pix) {
		t.Fatal("preview changed the terminal before saving")
	}
	if err := settings.Click("Save"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if bytes.Equal(before.Pix, v.Image().Pix) {
		t.Fatal("full-width forms did not redraw terminal glyphs")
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
	if err := a.saveSettings(cfg.Fonts, cfg.HC, "system", cfg.TerminalTheme, cfg.TerminalNotifications, a.sounds); err != nil {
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
