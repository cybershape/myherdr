package desktop

import (
	"strconv"
	"strings"

	"myherdr/internal/config"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type soundDraft struct {
	done, blocked         *ui.Signal[bool]
	donePath, blockedPath *ui.Signal[string]
	volume                *ui.Signal[float64]
	problem               *ui.Signal[string]
}

func newSoundDraft(settings config.Sounds) soundDraft {
	return soundDraft{
		done: ui.NewSignal(settings.Done.Enabled), donePath: ui.NewSignal(settings.Done.Path),
		blocked: ui.NewSignal(settings.Blocked.Enabled), blockedPath: ui.NewSignal(settings.Blocked.Path),
		volume: ui.NewSignal(float64(settings.Volume)), problem: ui.NewSignal(""),
	}
}

func (d soundDraft) value() config.Sounds {
	return config.Sounds{
		Done:    config.Sound{Enabled: d.done.Peek(), Path: strings.TrimSpace(d.donePath.Peek())},
		Blocked: config.Sound{Enabled: d.blocked.Peek(), Path: strings.TrimSpace(d.blockedPath.Peek())},
		Volume:  int(d.volume.Peek()),
	}
}

func (d soundDraft) reset() {
	defaults := config.DefaultSounds()
	d.done.Set(defaults.Done.Enabled)
	d.donePath.Set(defaults.Done.Path)
	d.blocked.Set(defaults.Blocked.Enabled)
	d.blockedPath.Set(defaults.Blocked.Path)
	d.volume.Set(float64(defaults.Volume))
	d.problem.Set("")
}

func (a *app) soundSettings(d soundDraft) {
	ui.Text("Sounds").Style(s.FontSize(16), s.FontWeight(s.Semibold))
	ui.Text("Play a sound when a terminal enters the selected state.").Style(s.TextColor(muted))
	clearProblem := func() { d.problem.Set("") }
	row := func(title, cue string, enabled *ui.Signal[bool], path *ui.Signal[string]) {
		ui.Checkbox(enabled, title).OnChange(clearProblem).Style(s.PaddingTop(8))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			field := ui.TextInput(path).Label(title + " sound path").Placeholder("Studio · " + cue).OnChange(clearProblem)
			tooltip(field, "Clear the path to use Studio · "+cue).Style(expand)
			ui.Button("Choose…").Label("Choose " + title + " sound").OnClick(func() {
				files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Title:   "Choose " + title + " sound",
					Filters: []mygo.FileFilter{{Name: "Audio", Extensions: []string{"mp3", "wav"}}},
				})
				if err != nil {
					d.problem.Set(err.Error())
				} else if len(files) > 0 {
					path.Set(files[0])
					clearProblem()
				}
			})
			preview := ui.Button("Preview").Label("Preview " + title + " sound")
			preview.Disabled(func() bool { return a.playSound == nil || d.volume.Get() == 0 }).OnClick(func() {
				clip, err := loadSound(strings.TrimSpace(path.Peek()), cue)
				if err != nil {
					d.problem.Set(title + " sound: " + err.Error())
					return
				}
				clearProblem()
				a.playSound(clip, int(d.volume.Peek()))
			})
		})
	}
	row("Done", doneCue, d.done, d.donePath)
	row("Blocked", blockedCue, d.blocked, d.blockedPath)
	ui.Text("MP3 or WAV, up to 8 MB and 30 s. Clear a path to use the default.").Style(s.TextColor(muted))
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.PaddingTop(8)).Children(func() {
		ui.Text("Volume").Style(s.FontWeight(s.Semibold))
		ui.StepSlider(d.volume, 0, 100, 1).Label("Sound volume").Style(expand)
		ui.Text(func() string { return strconv.Itoa(int(d.volume.Get())) + "%" }).Style(s.Width(42))
	})
	ui.Dynamic(func() {
		if msg := d.problem.Get(); msg != "" {
			tooltip(ui.Text(msg).Style(single, s.TextColor(warning)), msg)
		}
	})
}
