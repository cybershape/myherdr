package desktop

import (
	"slices"
	"strings"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) uiFont() s.Attr {
	return s.Of(s.Font(func() string { return a.fonts.Get().UIFamily }), a.uiSize(0),
		s.FontWeight(func() s.Weight { return s.Weight(a.fonts.Get().UIWeight) }))
}

func (a *app) uiSize(offset float32) s.Attr {
	return s.FontSize(func() float32 { return max(9, a.fonts.Get().UISize+offset) })
}

func terminalFamily(primary, fallback string) string {
	if primary == "" {
		primary = "monospace"
	}
	if fallback == "" || fallback == primary {
		return primary
	}
	return primary + ", " + fallback
}

func terminalFont(f config.Fonts) terminal.Font {
	return terminal.Font{Family: terminalFamily(f.TerminalFamily, f.TerminalFallback), Size: f.TerminalSize, Weight: f.TerminalWeight}
}

func (a *app) showSettings() { a.settingsOpen.Set(true) }

var themeSources = []mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}

func (a *app) saveSettings(f config.Fonts, hc string, theme mygo.ThemeSource) error {
	hc = strings.TrimSpace(hc)
	if hc == "hc" {
		hc = ""
	}
	if hc != "" && hc != a.client.HC {
		if _, err := core.ResolveHC(hc); err != nil {
			return err
		}
	}
	if err := config.SaveSettings(f, hc, string(theme)); err != nil {
		return err
	}
	a.theme.Set(theme)
	if a.client.HC != hc {
		a.client.HC = hc
		if a.client.SSH == "" && a.watchCtx != nil {
			a.stopWatch()
			a.watchCtx = nil
			a.refreshing, a.refreshAgain = false, false
			a.listErr = ""
			a.refresh()
		}
	}
	prev := a.fonts.Peek()
	a.fonts.Set(f)
	if prev.TerminalFamily != f.TerminalFamily || prev.TerminalFallback != f.TerminalFallback || prev.TerminalSize != f.TerminalSize || prev.TerminalWeight != f.TerminalWeight {
		for _, t := range a.panes {
			t.term.SetFont(terminalFont(f))
		}
	}
	return nil
}

var weightNames = []string{"100 极细", "200 特细", "300 细体", "400 常规", "500 中等", "600 半粗", "700 粗体", "800 特粗", "900 黑体"}

func weightName(weight int) string {
	if weight == 0 {
		weight = 400
	}
	return weightNames[weight/100-1]
}

func fontWeight(choice *ui.Signal[string]) int {
	return (slices.Index(weightNames, choice.Get()) + 1) * 100
}

type fontPicker struct {
	choice      *ui.Signal[string]
	defaultName string
}

func newFontPicker(family, defaultName string) fontPicker {
	if family == "" {
		family = defaultName
	}
	return fontPicker{ui.NewSignal(family), defaultName}
}

func (p fontPicker) family() string {
	if name := p.choice.Get(); name != p.defaultName {
		return name
	}
	return ""
}

func (p fontPicker) row(title string, names []string, weight *ui.Signal[string], size *ui.Signal[float64], low, high float64) {
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Text(title).Style(s.Width(84), s.FontWeight(s.Semibold), s.NoShrink(true))
		ui.Combobox(p.choice, append([]string{p.defaultName}, names...)).Label(title).Style(expand)
		if weight != nil {
			label := strings.TrimSuffix(title, "字体") + "字重"
			ui.Select(weight, weightNames).Label(label).Tooltip(label).Style(s.MinWidth(104), s.NoShrink(true))
		}
		if size != nil {
			n := ui.NumberInput(size, low, high, 1, ui.NumberInputOptions{KeepPrecision: true}).Label(title + "大小")
			n.Input().Style(s.Width(56))
			n.Decrease().Label("减小" + title)
			n.Increase().Label("增大" + title)
		}
	})
}

func fontPreview(sample string, family func() string, weight *ui.Signal[string], size *ui.Signal[float64]) {
	ui.Row().Style(s.Height(38), s.Align(s.Center), s.Background(background), s.Radius(7), s.Padding(0, 14), s.Overflow(s.Clip)).Children(func() {
		ui.Text(sample).Style(s.Font(family), s.FontSize(size), s.FontWeight(func() s.Weight { return s.Weight(fontWeight(weight)) }), s.TextColor(foreground), single)
	})
}

func (a *app) settingsDialog(dialog ui.Element) {
	zoomShortcuts()
	appearance := ui.NewSignal(slices.Index(themeSources, a.theme.Peek()))
	hc := ui.NewSignal(a.client.HC)
	current := a.fonts.Peek()
	interfaceFont := newFontPicker(current.UIFamily, "系统默认")
	consoleFont := newFontPicker(current.TerminalFamily, "默认等宽字体")
	fallback := newFontPicker(current.TerminalFallback, "系统自动回退")
	uiWeight := ui.NewSignal(weightName(current.UIWeight))
	terminalWeight := ui.NewSignal(weightName(current.TerminalWeight))
	uiSize := ui.NewSignal(float64(current.UISize))
	terminalSize := ui.NewSignal(float64(current.TerminalSize))
	var all, mono []string
	for _, family := range ui.FontFamilies() {
		all = append(all, family.Name)
		if family.Monospaced {
			mono = append(mono, family.Name)
		}
	}
	problem := ui.NewSignal("")
	dialog.Label("设置").Style(s.Width(588), s.Padding(16), s.Gap(7), s.Background(panel), s.TextColor(foreground), a.uiFont(), s.FontSize(13))
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		ui.Text("设置").Style(expand, s.FontSize(18), s.FontWeight(s.Semibold))
		ui.Text("外观").Style(s.TextColor(muted), s.MarginRight(10))
		ui.Segmented(appearance, "跟随系统", "浅色", "深色").Label("外观")
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		hint := "hc 留空时先查 ~/.local/bin，再查 PATH"
		if a.client.SSH != "" {
			hint = "SSH 连接使用远端 hc，本机路径仅对本地连接生效"
		}
		ui.Text("本机 hc").Tooltip(hint).Style(s.Width(84), s.FontWeight(s.Semibold), s.NoShrink(true))
		detect := func() string {
			path, err := core.ResolveHC("")
			if err != nil {
				return "未找到 hc，请填写可执行文件路径"
			}
			return "自动检测 · " + path
		}
		placeholder := ui.NewSignal(detect())
		ui.TextInput(hc).Placeholder(placeholder).Label("hc 路径").Tooltip(hint).Style(expand)
		ui.Button("自动检测").OnClick(func() {
			hc.Set("")
			problem.Set("")
			placeholder.Set(detect())
		})
	})
	interfaceFont.row("界面字体", all, uiWeight, uiSize, config.MinUISize, config.MaxUISize)
	fontPreview("MyHerdr   本机  /  开发会话   012345", interfaceFont.family, uiWeight, uiSize)
	consoleFont.row("终端字体", mono, terminalWeight, terminalSize, config.MinTerminalSize, config.MaxTerminalSize)
	fallback.row("终端回退字体", all, nil, nil, 0, 0)
	fontPreview("$ echo '你好 MyHerdr'   0O 1Il {} []   \ue0a0 main \ue0b0", func() string {
		return terminalFamily(consoleFont.family(), fallback.family())
	}, terminalWeight, terminalSize)
	ui.Dynamic(func() {
		if msg := problem.Get(); msg != "" {
			ui.Text("保存失败，"+msg).Style(single, s.TextColor(warning)).Tooltip(msg)
		}
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Button("恢复默认").OnClick(func() {
			hc.Set("")
			problem.Set("")
			appearance.Set(0)
			defaults := config.DefaultFonts()
			interfaceFont.choice.Set(interfaceFont.defaultName)
			consoleFont.choice.Set(consoleFont.defaultName)
			fallback.choice.Set(fallback.defaultName)
			uiWeight.Set(weightName(defaults.UIWeight))
			terminalWeight.Set(weightName(defaults.TerminalWeight))
			uiSize.Set(float64(defaults.UISize))
			terminalSize.Set(float64(defaults.TerminalSize))
		})
		ui.Box().Style(expand)
		ui.Button("取消").OnClick(func() { a.settingsOpen.Set(false) })
		ui.PrimaryButton("保存").Style(s.Background(accent), s.TextColor(background)).OnClick(func() {
			err := a.saveSettings(config.Fonts{
				UIFamily: interfaceFont.family(), UISize: float32(uiSize.Peek()), UIWeight: fontWeight(uiWeight),
				TerminalFamily: consoleFont.family(), TerminalSize: float32(terminalSize.Peek()),
				TerminalFallback: fallback.family(), TerminalWeight: fontWeight(terminalWeight),
			}, hc.Peek(), themeSources[appearance.Peek()])
			if err != nil {
				problem.Set(err.Error())
				return
			}
			a.settingsOpen.Set(false)
		})
	})
}
