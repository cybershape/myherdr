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
	features, _ := config.ParseFontFeatures(f.TerminalFeatures)
	return terminal.Font{
		Features: features,
		Family:   terminalFamily(f.TerminalFamily, f.TerminalFallback),
		Size:     f.TerminalSize, Weight: f.TerminalWeight,
		Antialiased: f.TerminalAntialiased, Thicken: f.TerminalThicken,
	}
}

func (a *app) showSettings() { a.settingsOpen.Set(true) }

var themeSources = []mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}

func (a *app) saveSettings(f config.Fonts, hc string, theme mygo.ThemeSource, names config.TerminalTheme, terminalNotifications bool, sounds statusSounds) error {
	hc = strings.TrimSpace(hc)
	if hc == "hc" {
		hc = ""
	}
	if hc != "" && hc != a.client.HC {
		if _, err := core.ResolveHC(hc); err != nil {
			return err
		}
	}
	next, err := loadTerminalThemes(names)
	if err != nil {
		return err
	}
	if err := config.SaveSettings(f, hc, string(theme), names, terminalNotifications, sounds.settings); err != nil {
		return err
	}
	if a.terminalNotifications && !terminalNotifications {
		for _, t := range a.panes {
			t.notice = ""
		}
		a.changed()
	}
	a.terminalNotifications = terminalNotifications
	a.sounds = sounds
	a.theme.Set(theme)
	prevTheme := a.terminalTheme.Peek()
	a.terminalTheme.Set(next)
	if *prevTheme.light != *next.light || *prevTheme.dark != *next.dark {
		for _, pane := range a.panes {
			pane.term.SetTheme(next.light, next.dark)
		}
	}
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
		prev.TerminalWeight != f.TerminalWeight || prev.TerminalFeatures != f.TerminalFeatures ||
		prev.TerminalAntialiased != f.TerminalAntialiased || prev.TerminalThicken != f.TerminalThicken {
		font := terminalFont(f)
		for _, t := range a.panes {
			t.term.SetFont(font)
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

type choicePicker struct {
	choice      *ui.Signal[string]
	defaultName string
}

func newChoicePicker(value, defaultName string) choicePicker {
	if value == "" {
		value = defaultName
	}
	return choicePicker{ui.NewSignal(value), defaultName}
}

func (p choicePicker) value() string {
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

func (p choicePicker) fontRow(title string, names []string, weight *ui.Signal[string], size *ui.Signal[float64], low, high float64) {
	appearanceRow(title, func() {
		tooltip(ui.Combobox(p.choice, append([]string{p.defaultName}, names...)).Label(title), p.choice).Style(expand)
		if weight != nil {
			label := title + " weight"
			input := ui.Autocomplete(weight, weightNames, ui.AutocompleteOptions{OpenOnClick: true})
			tooltip(input.Label(label), label+" (100–900)").Style(s.Width(116), s.NoShrink(true))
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
	soundsPage
	machinesPage
)

func settingsNavigation(page *ui.Signal[int], busy *ui.Signal[bool]) {
	ui.Column().Style(s.Width(122), s.NoShrink(true), s.Background(background), s.Padding(16, 8), s.Gap(5)).Children(func() {
		ui.Text("Settings").Style(s.FontSize(18), s.FontWeight(s.Semibold), s.Padding(0, 8, 10))
		for i, title := range []string{"General", "Appearance", "Sounds", "Machines"} {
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
		tooltip(ui.TextInput(hc).Placeholder(placeholder).Label("hc path"), hint).Style(expand)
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

func terminalThemeRows(light, dark choicePicker, font func() ui.Font) {
	names, dir, err := terminalThemeNames()
	hint := "Add Ghostty theme files to " + dir
	if err != nil {
		hint = err.Error()
	}
	row := func(title string, picker choicePicker, fallback *terminal.Theme) {
		appearanceRow(title, func() {
			tooltip(ui.Combobox(picker.choice, append([]string{picker.defaultName}, names...)).Label(title), hint).Style(expand)
			ui.DynamicOn(picker.value, func(name string) {
				colors, err := loadTerminalTheme(name, fallback)
				preview := s.Of(s.Width(144), s.Height(30), s.NoShrink(true), s.Radius(6), s.Overflow(s.Clip))
				if err != nil {
					tooltip(ui.Text("Invalid theme"), err.Error()).Style(preview, single, s.TextColor(warning))
					return
				}
				ui.Dynamic(func() {
					f := font()
					glyphs := ui.Shape("$ 0O 1Il => \ue0a0 \ue0b0", f)
					metrics := f.Metrics()
					ui.Box().Label(title+" preview").Style(preview, s.Background(colors.Background)).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Glyphs(glyphs, r.X+8, r.Y+(r.H+metrics.Ascent-metrics.Descent)/2, colors.Foreground)
					})
				})
			})
		})
	}
	row("Light theme", light, alabasterLight)
	row("Dark theme", dark, darkTerminal)
}

func (a *app) settingsDialog(dialog ui.Element) {
	a.zoomShortcuts()
	appearance := ui.NewSignal(slices.Index(themeSources, a.theme.Peek()))
	names := a.terminalTheme.Peek().names
	lightTheme := newChoicePicker(names.Light, "Default (light)")
	darkTheme := newChoicePicker(names.Dark, "Default (dark)")
	hc := ui.NewSignal(a.client.HC)
	notifications := ui.NewSignal(a.terminalNotifications)
	sounds := newSoundDraft(a.sounds.settings)
	current := a.fonts.Peek()
	interfaceFont := newChoicePicker(current.UIFamily, "System")
	consoleFont := newChoicePicker(current.TerminalFamily, "Monospace")
	fallback := newChoicePicker(current.TerminalFallback, "System fallback")
	uiWeight := ui.NewSignal(weightName(current.UIWeight))
	terminalWeight := ui.NewSignal(weightName(current.TerminalWeight))
	terminalFeatures := ui.NewSignal(current.TerminalFeatures)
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
			switch index {
			case generalPage:
				a.generalSettings(hc, problem, notifications)
				ui.Box().Style(expand)
			case soundsPage:
				a.soundSettings(sounds)
				ui.Box().Style(expand)
			case appearancePage:
				ui.ScrollView().Style(expand, s.Gap(2)).Children(func() {
					appearanceRow("Theme", func() {
						ui.Segmented(appearance, "System", "Light", "Dark").Label("Theme")
					})
					terminalThemeRows(lightTheme, darkTheme, func() ui.Font {
						mode := smoothing.Get()
						features, _ := config.ParseFontFeatures(terminalFeatures.Get())
						return ui.Font{
							Features: strings.Join(features, ","),
							Family:   terminalFamily(consoleFont.value(), fallback.value()),
							Size:     float32(terminalSize.Get()), Weight: fontWeight(terminalWeight),
							Antialiased: mode == smoothingAntialiased, Thicken: mode == smoothingThicken,
						}
					})
					interfaceFont.fontRow("UI font", all, uiWeight, uiSize, config.MinUISize, config.MaxUISize)
					ui.Row().Style(s.Height(30), s.Background(background), s.Radius(7), s.Overflow(s.Clip), s.Align(s.Center), s.Padding(0, 14)).Children(func() {
						ui.Text("MyHerdr Aa 0123").Style(s.Font(interfaceFont.value), s.FontSize(uiSize), s.FontWeight(func() s.Weight { return s.Weight(fontWeight(uiWeight)) }), s.TextColor(foreground), single)
					})
					consoleFont.fontRow("Terminal font", mono, terminalWeight, terminalSize, config.MinTerminalSize, config.MaxTerminalSize)
					fallback.fontRow("Fallback font", all, nil, nil, 0, 0)
					appearanceRow("Font features", func() {
						input := ui.TextInput(terminalFeatures).Label("Terminal font features").Placeholder("ss01, -calt, cv05=2")
						tip := "Comma-separated OpenType features. Use -calt, -liga to disable ligatures. Leave blank for font defaults."
						tooltip(input.Style(expand), tip)
					})
					appearanceRow("Smoothing", func() {
						modes := ui.Segmented(smoothing, "Default", "Antialiased", "Thicken")
						modes.Label("Terminal font smoothing")
						tooltip(modes.Choice(smoothingDefault), "Use the system font smoothing settings.")
						tooltip(modes.Choice(smoothingAntialiased), "Disable macOS font smoothing for thinner terminal text.")
						tooltip(modes.Choice(smoothingThicken), "Use maximum macOS font smoothing for thicker terminal text.")
					})
				})
			}
			ui.Dynamic(func() {
				if msg := problem.Get(); msg != "" {
					tooltip(ui.Text("Could not save. "+msg).Style(single, s.TextColor(warning)), msg)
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
					if index == soundsPage {
						sounds.reset()
						return
					}
					appearance.Set(0)
					lightTheme.choice.Set(lightTheme.defaultName)
					darkTheme.choice.Set(darkTheme.defaultName)
					defaults := config.DefaultFonts()
					interfaceFont.choice.Set(interfaceFont.defaultName)
					consoleFont.choice.Set(consoleFont.defaultName)
					fallback.choice.Set(fallback.defaultName)
					uiWeight.Set(weightName(defaults.UIWeight))
					terminalWeight.Set(weightName(defaults.TerminalWeight))
					terminalFeatures.Set(defaults.TerminalFeatures)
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
					nextSounds := a.sounds
					if settings := sounds.value(); settings != nextSounds.settings {
						var err error
						nextSounds, err = loadStatusSounds(settings)
						if err != nil {
							page.Set(soundsPage)
							sounds.problem.Set(err.Error())
							return
						}
					}
					themes := config.TerminalTheme{Light: lightTheme.value(), Dark: darkTheme.value()}
					err := a.saveSettings(config.Fonts{
						UIFamily: interfaceFont.value(), UISize: float32(uiSize.Peek()), UIWeight: uiValue,
						TerminalFamily: consoleFont.value(), TerminalSize: float32(terminalSize.Peek()),
						TerminalFallback: fallback.value(), TerminalWeight: terminalValue,
						TerminalFeatures:    strings.TrimSpace(terminalFeatures.Peek()),
						TerminalAntialiased: smoothing.Peek() == smoothingAntialiased,
						TerminalThicken:     smoothing.Peek() == smoothingThicken,
					}, hc.Peek(), themeSources[appearance.Peek()], themes, notifications.Peek(), nextSounds)
					if err != nil {
						if err == config.ErrFontFeatures {
							page.Set(appearancePage)
						}
						problem.Set(err.Error())
						return
					}
					a.settingsOpen.Set(false)
				})
			})
		})
	})
}
