package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

func TestStatusSoundTransitions(t *testing.T) {
	a := newApp(config.Config{Sounds: config.DefaultSounds()})
	defer a.shutdown()
	var played []*audio.Sound
	a.playSound = func(clip *audio.Sound, volume int) {
		if volume != 100 {
			t.Fatal(volume)
		}
		played = append(played, clip)
	}
	event := func(kind, address, state string) {
		a.onEvent(core.Event{Type: kind, Terminal: address, Data: core.Session{Status: core.ProgramStatus{State: state}}})
	}
	a.onEvent(core.Event{Type: "snapshot", Terminals: []core.Session{
		{Address: "t1", Status: core.ProgramStatus{State: "blocked"}},
		{Address: "dev/t1", Status: core.ProgramStatus{State: "working"}},
	}})
	event("status", "t1", "blocked")
	event("status", "t1", "done")
	event("status", "t1", "done")
	event("turn", "t1", "")
	event("labels", "t1", "")
	event("status", "dev/t1", "done")
	event("record", "t1", "blocked")
	event("status", "t1", "blocked")
	event("status", "t1", "working")
	event("status", "t1", "blocked")
	event("status", "dev/t1", "idle")
	event("status", "dev/t1", "done")
	event("removed", "t1", "")
	event("created", "t1", "done")
	a.onEvent(core.Event{Type: "snapshot", Terminals: []core.Session{{Address: "t1", Status: core.ProgramStatus{State: "blocked"}}}})
	event("status", "t1", "blocked")
	a.sounds.settings.Volume = 0
	event("status", "t1", "done")
	done, blocked := a.sounds.done, a.sounds.blocked
	if !slices.Equal(played, []*audio.Sound{done, done, blocked, blocked, done}) {
		t.Fatalf("played %v, done %p, blocked %p", played, done, blocked)
	}
}

func TestStatusSoundFiles(t *testing.T) {
	settings := config.DefaultSounds()
	defaults, err := loadStatusSounds(settings)
	if err != nil || defaults.done.Duration() <= 0 || defaults.blocked.Duration() <= 0 || defaults.done.Duration() == defaults.blocked.Duration() {
		t.Fatal(defaults, err)
	}
	t.Setenv("HOME", t.TempDir())
	var wav bytes.Buffer
	if err := defaults.blocked.WriteWAV(&wav); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("HOME"), "my sound.wav")
	if err := os.WriteFile(path, wav.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	settings.Done.Path = "~/my sound.wav"
	settings.Blocked.Enabled = false
	custom, err := loadStatusSounds(settings)
	if err != nil || custom.done.Duration() != defaults.blocked.Duration() || custom.blocked != nil {
		t.Fatal(custom, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	fallback, err := loadStatusSounds(settings)
	if err == nil || fallback.done.Duration() != defaults.done.Duration() || fallback.blocked != nil {
		t.Fatal(fallback, err)
	}
}

func TestSoundSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	defer a.shutdown()
	var preview time.Duration
	var gain int
	a.playSound = func(clip *audio.Sound, volume int) { preview, gain = clip.Duration(), volume }
	v := ui.NewTester(a.view, 650, 400)
	defer v.Close()
	click := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if err := v.Click(label); err != nil {
				t.Fatal(err, v.Texts())
			}
		}
	}
	open := func() {
		v.KeyPress(ui.Cmd, ui.KeyComma)
		click("Sounds")
	}
	open()
	click("Preview Done sound")
	if preview != a.sounds.done.Duration() || gain != 100 {
		t.Fatal(preview, gain)
	}
	click("Preview Blocked sound")
	if preview != a.sounds.blocked.Duration() || gain != 100 {
		t.Fatal(preview, gain)
	}
	click("Blocked", "Done sound path")
	v.Type("missing.wav")
	click("Save")
	if !a.settingsOpen.Peek() || !v.HasText("Done sound") || a.sounds.settings != cfg.Sounds {
		t.Fatal(v.Texts(), a.sounds.settings)
	}
	click("Cancel")
	open()
	click("Blocked", "Done sound path")
	path, err := filepath.Abs("sounds/studio/warning.mp3")
	if err != nil {
		t.Fatal(err)
	}
	v.Type(path)
	click("Sound volume", "Preview Done sound")
	if preview != a.sounds.blocked.Duration() || gain <= 0 || gain >= 100 {
		t.Fatal(preview, gain, v.Texts())
	}
	click("General", "Save")
	saved, err := config.Load()
	if err != nil || saved.Sounds != a.sounds.settings || saved.Sounds.Done.Path != path || saved.Sounds.Blocked.Enabled || saved.Sounds.Volume != gain || a.sounds.blocked != nil {
		t.Fatal(saved.Sounds, a.sounds.settings, err, v.Texts())
	}
	preview = 0
	a.soundTransition("working", "blocked")
	if preview != 0 {
		t.Fatal("muted blocked sound was played")
	}
	a.soundTransition("blocked", "done")
	if preview != a.sounds.done.Duration() || gain != saved.Sounds.Volume {
		t.Fatal("saved sound did not take effect", preview, gain)
	}
	open()
	click("Restore Defaults", "Save")
	if saved, err := config.Load(); err != nil || saved.Sounds != cfg.Sounds || a.sounds.settings != cfg.Sounds {
		t.Fatal(saved.Sounds, err)
	}
}
