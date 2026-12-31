package desktop

import (
	"slices"
	"strconv"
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
	return terminal.Font{
		Family: terminalFamily(f.TerminalFamily, f.TerminalFallback),
		Size:   f.TerminalSize, Weight: f.TerminalWeight,
		Antialiased: f.TerminalAntialiased, Thicken: f.TerminalThicken,
	}
}

func (a *app) showSettings() { a.settingsOpen.Set(true) }

var themeSources = []mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}

func (a *app) saveSettings(f config.Fonts, hc string, theme mygo.ThemeSource, terminalNotifications bool) error {
	hc = strings.TrimSpace(hc)
	if hc == "hc" {
		hc = ""
	}
	if hc != "" && hc != a.client.HC {
		if _, err := core.ResolveHC(hc); err != nil {
			return err
		}
	}
	if err := config.SaveSettings(f, hc, string(theme), terminalNotifications); err != nil {
		return err
	}
	if a.terminalNotifications && !terminalNotifications {
		for _, t := range a.panes {
			t.notice = ""
		}
		a.changed()
	}
	a.terminalNotifications = terminalNotifications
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
	if prev.TerminalFamily != f.TerminalFamily || prev.TerminalFallback != f.TerminalFallback || prev.TerminalSize != f.TerminalSize ||
		prev.TerminalWeight != f.TerminalWeight || prev.TerminalAntialiased != f.TerminalAntialiased || prev.TerminalThicken != f.TerminalThicken {
		for _, t := range a.panes {
			t.term.SetFont(terminalFont(f))
		}
	}
	return nil
}

var weightNames = []string{"100 Thin", "200 Extra Light", "300 Light", "400 Regular", "500 Medium", "600 Semi Bold", "700 Bold", "800 Extra Bold", "900 Black"}

func weightName(weight int) string {
	if weight == 0 {
		weight = 400
	}
	if config.ValidWeight(weight) && weight%100 == 0 {
		return weightNames[weight/100-1]
	}
	return strconv.Itoa(weight)
}

func fontWeight(choice *ui.Signal[string]) int {
	value := strings.TrimSpace(choice.Get())
	if i := slices.Index(weightNames, value); i >= 0 {
		return (i + 1) * 100
	}
	weight, err := strconv.Atoi(value)
	if err != nil || !config.ValidWeight(weight) {
		return 0
	}
	return weight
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

func appearanceRow(title string, controls func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.Width(118), s.FontWeight(s.Semibold), s.NoShrink(true), single)
		controls()
	})
}

func (p fontPicker) row(title string, names []string, weight *ui.Signal[string], size *ui.Signal[float64], low, high float64) {
	appearanceRow(title, func() {
		ui.Combobox(p.choice, append([]string{p.defaultName}, names...)).Label(title).Tooltip(p.choice).Style(expand)
		if weight != nil {
			label := title + " weight"
			input := ui.Autocomplete(weight, weightNames, ui.AutocompleteOptions{OpenOnClick: true})
			input.Label(label).Tooltip(label+" (100–900)").Style(s.Width(116), s.NoShrink(true))
			input.OnPress(func(down bool) {
				if !down {
					input.SetTextSelection(0, len([]rune(weight.Peek())))
				}
			})
		}
		if size != nil {
			n := ui.NumberInput(size, low, high, 1, ui.NumberInputOptions{KeepPrecision: true}).Label(title + " size")
			n.Input().Style(s.Width(46))
			n.Decrease().Label("Decrease " + title + " size")
			n.Increase().Label("Increase " + title + " size")
		}
	})
}

const (
	smoothingDefault = iota
	smoothingAntialiased
	smoothingThicken
)

func terminalSmoothing(f config.Fonts) int {
	if f.TerminalThicken {
		return smoothingThicken
	}
	if f.TerminalAntialiased {
		return smoothingAntialiased
	}
	return smoothingDefault
}

const (
	generalPage = iota
	appearancePage
	machinesPage
)

func settingsNavigation(page *ui.Signal[int], busy *ui.Signal[bool]) {
	ui.Column().Style(s.Width(122), s.NoShrink(true), s.Background(background), s.Padding(16, 8), s.Gap(5)).Children(func() {
		ui.Text("Settings").Style(s.FontSize(18), s.FontWeight(s.Semibold), s.Padding(0, 8, 10))
		for i, title := range []string{"General", "Appearance", "Machines"} {
			ui.Row().Label(title).Role(ui.RoleButton).Disabled(busy).OnClick(func() { page.Set(i) }).Style(
				s.Height(34), s.Align(s.Center), s.Padding(0, 10), s.Radius(7), clickable,
				s.Background(func() s.Color {
					if page.Get() == i {
						return selected
					}
					return background
				}),
			).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Medium), s.TextColor(func() s.Color {
					if page.Get() == i {
						return accent
					}
					return foreground
				}))
			})
		}
	})
}

func (a *app) generalSettings(hc, problem *ui.Signal[string], notifications *ui.Signal[bool]) {
	ui.Text("General").Style(s.FontSize(16), s.FontWeight(s.Semibold))
	hint := "Leave blank to search ~/.local/bin first, then PATH."
	if a.client.SSH != "" {
		hint = "SSH uses hc on the remote machine. This path applies only to local connections."
	}
	ui.Text("Local hc").Style(s.FontWeight(s.Semibold), s.PaddingTop(12))
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		detect := func() string {
			path, err := core.ResolveHC("")
			if err != nil {
				return "hc not found. Enter the path to the executable."
			}
			return "Auto-detect · " + path
		}
		placeholder := ui.NewSignal(detect())
		ui.TextInput(hc).Placeholder(placeholder).Label("hc path").Tooltip(hint).Style(expand)
		ui.Button("Auto-detect").OnClick(func() {
			hc.Set("")
			problem.Set("")
			placeholder.Set(detect())
		})
	})
	ui.Text(hint).Style(s.TextColor(muted))
	ui.Text("Terminal").Style(s.FontWeight(s.Semibold), s.PaddingTop(12))
	ui.Checkbox(notifications, "Show terminal notifications")
}

func (a *app) settingsDialog(dialog ui.Element) {
	a.zoomShortcuts()
	appearance := ui.NewSignal(slices.Index(themeSources, a.theme.Peek()))
	hc := ui.NewSignal(a.client.HC)
	notifications := ui.NewSignal(a.terminalNotifications)
	current := a.fonts.Peek()
	interfaceFont := newFontPicker(current.UIFamily, "System")
	consoleFont := newFontPicker(current.TerminalFamily, "Monospace")
	fallback := newFontPicker(current.TerminalFallback, "System fallback")
	uiWeight := ui.NewSignal(weightName(current.UIWeight))
	terminalWeight := ui.NewSignal(weightName(current.TerminalWeight))
	smoothing := ui.NewSignal(terminalSmoothing(current))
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
	dialog.Label("Settings").Style(s.Direction(s.Horizontal), s.Width(760), s.MaxWidth(s.Percent(100)), s.Height(380), s.Padding(0), s.Gap(0), s.Overflow(s.Clip), s.Background(panel), s.TextColor(foreground), a.uiFont(), s.FontSize(13))
	page := ui.NewSignal(generalPage)
	busy := ui.NewSignal(false)
	ui.Watch(a.settingsOpen.Get, func(open, _ bool) {
		if !open && busy.Peek() {
			a.settingsOpen.Set(true)
		}
	})
	settingsNavigation(page, busy)
	ui.Column().Style(expand, s.Padding(14, 16), s.Gap(7)).Children(func() {
		ui.DynamicOn(page.Get, func(index int) {
			if index == machinesPage {
				a.machineSettings(busy)
				return
			}
			if index == generalPage {
				a.generalSettings(hc, problem, notifications)
			} else {
				ui.Text("Appearance").Style(s.FontSize(16), s.FontWeight(s.Semibold))
				appearanceRow("Theme", func() {
					ui.Segmented(appearance, "System", "Light", "Dark").Label("Theme")
				})
				interfaceFont.row("UI font", all, uiWeight, uiSize, config.MinUISize, config.MaxUISize)
				preview := s.Of(s.Height(34), s.Background(background), s.Radius(7), s.Overflow(s.Clip))
				ui.Row().Style(preview, s.Align(s.Center), s.Padding(0, 14)).Children(func() {
					ui.Text("MyHerdr Aa 0123").Style(s.Font(interfaceFont.family), s.FontSize(uiSize), s.FontWeight(func() s.Weight { return s.Weight(fontWeight(uiWeight)) }), s.TextColor(foreground), single)
				})
				consoleFont.row("Terminal font", mono, terminalWeight, terminalSize, config.MinTerminalSize, config.MaxTerminalSize)
				fallback.row("Fallback font", all, nil, nil, 0, 0)
				appearanceRow("Smoothing", func() {
					modes := ui.Segmented(smoothing, "Default", "Antialiased", "Thicken")
					modes.Label("Terminal font smoothing")
					modes.Choice(smoothingDefault).Tooltip("Use the system font smoothing settings.")
					modes.Choice(smoothingAntialiased).Tooltip("Disable macOS font smoothing for thinner terminal text.")
					modes.Choice(smoothingThicken).Tooltip("Use maximum macOS font smoothing for thicker terminal text.")
				})
				ui.Dynamic(func() {
					mode := smoothing.Get()
					font := ui.Font{
						Family: terminalFamily(consoleFont.family(), fallback.family()),
						Size:   float32(terminalSize.Get()), Weight: fontWeight(terminalWeight),
						Antialiased: mode == smoothingAntialiased, Thicken: mode == smoothingThicken,
					}
					glyphs := ui.Shape("$ 0O 1Il \ue0a0 main \ue0b0", font)
					metrics := font.Metrics()
					ui.Box().Label("Terminal font preview").Style(preview).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Glyphs(glyphs, r.X+14, r.Y+(r.H+metrics.Ascent-metrics.Descent)/2, foreground)
					})
				})
			}
			ui.Box().Style(expand)
			ui.Dynamic(func() {
				if msg := problem.Get(); msg != "" {
					ui.Text("Could not save. "+msg).Style(single, s.TextColor(warning)).Tooltip(msg)
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Button("Restore Defaults").OnClick(func() {
					problem.Set("")
					if index == generalPage {
						hc.Set("")
						notifications.Set(false)
						return
					}
					appearance.Set(0)
					defaults := config.DefaultFonts()
					interfaceFont.choice.Set(interfaceFont.defaultName)
					consoleFont.choice.Set(consoleFont.defaultName)
					fallback.choice.Set(fallback.defaultName)
					uiWeight.Set(weightName(defaults.UIWeight))
					terminalWeight.Set(weightName(defaults.TerminalWeight))
					smoothing.Set(terminalSmoothing(defaults))
					uiSize.Set(float64(defaults.UISize))
					terminalSize.Set(float64(defaults.TerminalSize))
				})
				ui.Box().Style(expand)
				ui.Button("Cancel").OnClick(func() { a.settingsOpen.Set(false) })
				ui.PrimaryButton("Save").Style(s.Background(accent), s.TextColor(background)).OnClick(func() {
					uiValue, terminalValue := fontWeight(uiWeight), fontWeight(terminalWeight)
					if uiValue == 0 || terminalValue == 0 {
						page.Set(appearancePage)
						problem.Set("Enter a whole number from 100 to 900 for font weight.")
						return
					}
					err := a.saveSettings(config.Fonts{
						UIFamily: interfaceFont.family(), UISize: float32(uiSize.Peek()), UIWeight: uiValue,
						TerminalFamily: consoleFont.family(), TerminalSize: float32(terminalSize.Peek()),
						TerminalFallback: fallback.family(), TerminalWeight: terminalValue,
						TerminalAntialiased: smoothing.Peek() == smoothingAntialiased,
						TerminalThicken:     smoothing.Peek() == smoothingThicken,
					}, hc.Peek(), themeSources[appearance.Peek()], notifications.Peek())
					if err != nil {
						problem.Set(err.Error())
						return
					}
					a.settingsOpen.Set(false)
				})
			})
		})
	})
}
