package desktop

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"myherdr/internal/config"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
)

const (
	doneCue    = "Success"
	blockedCue = "Warning"
)

//go:embed sounds/studio/*.mp3
var studioSounds embed.FS

type statusSounds struct {
	settings      config.Sounds
	done, blocked *audio.Sound
}

func loadSound(path, cue string) (*audio.Sound, error) {
	if path == "" {
		data, err := studioSounds.ReadFile("sounds/studio/" + strings.ToLower(cue) + ".mp3")
		if err != nil {
			return nil, err
		}
		return audio.DecodeSound(data)
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, path[2:])
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 8<<20 {
		return nil, errors.New("Choose an MP3 or WAV file up to 8 MB.")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	decoder, _, err := audio.NewDecoder(f)
	if err != nil {
		return nil, err
	}
	if decoder.Len() > 30*int64(decoder.SampleRate()) {
		return nil, errors.New("Choose a sound up to 30 seconds long.")
	}
	sound, err := audio.ReadSound(decoder)
	if err != nil {
		return nil, err
	}
	if sound.Duration() == 0 {
		return nil, errors.New("The sound is empty.")
	}
	return sound, nil
}

func loadStatusSounds(settings config.Sounds) (statusSounds, error) {
	var problems []error
	load := func(title, cue string, setting config.Sound) *audio.Sound {
		if !setting.Enabled {
			return nil
		}
		sound, err := loadSound(setting.Path, cue)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s sound: %w", title, err))
			if setting.Path != "" {
				sound, _ = loadSound("", cue)
			}
		}
		return sound
	}
	sounds := statusSounds{
		settings: settings,
		done:     load("Done", doneCue, settings.Done),
		blocked:  load("Blocked", blockedCue, settings.Blocked),
	}
	return sounds, errors.Join(problems...)
}

func playSound(sound *audio.Sound, volume int) {
	sound.NewPlayer().SetVolume(float64(volume) / 100).Play()
}

func (a *app) soundTransition(previous, current string) {
	if previous == current || a.playSound == nil || a.sounds.settings.Volume == 0 {
		return
	}
	var sound *audio.Sound
	switch current {
	case "done":
		sound = a.sounds.done
	case "blocked":
		sound = a.sounds.blocked
	}
	if sound != nil {
		a.playSound(sound, a.sounds.settings.Volume)
	}
}
