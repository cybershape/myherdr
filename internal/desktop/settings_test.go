package desktop

import (
	"testing"

	"myherdr/internal/config"

	"github.com/egoist/mygo/ui"
)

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
	click("保存")
	got, err := config.Load()
	if err != nil || got.UIFamily != regular || got.TerminalFamily != mono || got.UISize != 14 || got.TerminalSize != 13 || got.Fonts != a.fonts.Peek() {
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
