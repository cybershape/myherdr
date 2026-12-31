package desktop

import (
	"myherdr/internal/config"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) uiFont() s.Attr {
	return s.Of(s.Font(func() string { return a.fonts.Get().UIFamily }), a.uiSize(0))
}

func (a *app) uiSize(offset float32) s.Attr {
	return s.FontSize(func() float32 { return max(9, a.fonts.Get().UISize+offset) })
}

func terminalFont(f config.Fonts) terminal.Font {
	return terminal.Font{Family: f.TerminalFamily, Size: f.TerminalSize}
}

func (a *app) showSettings() { a.settingsOpen.Set(true) }

func (a *app) saveFonts(f config.Fonts) error {
	if err := config.SaveFonts(f); err != nil {
		return err
	}
	prev := a.fonts.Peek()
	a.fonts.Set(f)
	if prev.TerminalFamily != f.TerminalFamily || prev.TerminalSize != f.TerminalSize {
		for _, t := range a.panes {
			t.term.SetFont(terminalFont(f))
		}
	}
	return nil
}

type fontPicker struct {
	choice   *ui.Signal[string]
	size     *ui.Signal[float64]
	fallback string
}

func newFontPicker(family string, size float32, fallback string) fontPicker {
	if family == "" {
		family = fallback
	}
	return fontPicker{ui.NewSignal(family), ui.NewSignal(float64(size)), fallback}
}

func (p fontPicker) family() string {
	if name := p.choice.Get(); name != p.fallback {
		return name
	}
	return ""
}

func (p fontPicker) reset(size float32) {
	p.choice.Set(p.fallback)
	p.size.Set(float64(size))
}

func (p fontPicker) view(title string, names []string, low, high float64, sample, defaultFont string) {
	ui.Column().Style(s.Gap(7)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Semibold), s.NoShrink(true))
			ui.Combobox(p.choice, append([]string{p.fallback}, names...)).Label(title).Style(expand)
			n := ui.NumberInput(p.size, low, high, 1, ui.NumberInputOptions{KeepPrecision: true}).Label(title + "大小")
			n.Input().Style(s.Width(56))
			n.Decrease().Label("减小" + title)
			n.Increase().Label("增大" + title)
		})
		ui.Row().Style(s.Height(56), s.Align(s.Center), s.Background(s.Hex(background)), s.Radius(7), s.Padding(0, 14), s.Overflow(s.Clip)).Children(func() {
			ui.Text(sample).Style(s.Font(func() string {
				if family := p.family(); family != "" {
					return family
				}
				return defaultFont
			}), s.FontSize(p.size), s.TextColor(s.Hex(foreground)), single)
		})
	})
}

func (a *app) settingsDialog(dialog ui.Element) {
	current := a.fonts.Peek()
	interfaceFont := newFontPicker(current.UIFamily, current.UISize, "系统默认")
	consoleFont := newFontPicker(current.TerminalFamily, current.TerminalSize, "默认等宽字体")
	var all, mono []string
	for _, family := range ui.FontFamilies() {
		all = append(all, family.Name)
		if family.Monospaced {
			mono = append(mono, family.Name)
		}
	}
	problem := ui.NewSignal("")
	dialog.Label("字体设置").Style(s.Width(532), s.Padding(20), s.Gap(16), s.Background(panel), s.TextColor(s.Hex(foreground)), s.FontSize(13))
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		ui.Text("字体设置").Style(expand, s.FontSize(18), s.FontWeight(s.Semibold))
		ui.Text("输入字体名筛选").Style(s.TextColor(muted), s.FontSize(12))
	})
	interfaceFont.view("界面字体", all, config.MinUISize, config.MaxUISize, "MyHerdr   本机  /  开发会话   012345", "")
	consoleFont.view("终端字体", mono, config.MinTerminalSize, config.MaxTerminalSize, "$ echo '你好 MyHerdr'   0O 1Il {} []", "monospace")
	ui.Dynamic(func() {
		if msg := problem.Get(); msg != "" {
			ui.Text("保存失败，"+msg).Style(single, s.TextColor(warning)).Tooltip(msg)
		}
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Button("恢复默认").OnClick(func() {
			defaults := config.DefaultFonts()
			interfaceFont.reset(defaults.UISize)
			consoleFont.reset(defaults.TerminalSize)
		})
		ui.Box().Style(expand)
		ui.Button("取消").OnClick(func() { a.settingsOpen.Set(false) })
		ui.PrimaryButton("保存").Style(s.Background(accent), s.TextColor(s.Hex(background))).OnClick(func() {
			err := a.saveFonts(config.Fonts{
				UIFamily: interfaceFont.family(), UISize: float32(interfaceFont.size.Peek()),
				TerminalFamily: consoleFont.family(), TerminalSize: float32(consoleFont.size.Peek()),
			})
			if err != nil {
				problem.Set(err.Error())
				return
			}
			a.settingsOpen.Set(false)
		})
	})
}
