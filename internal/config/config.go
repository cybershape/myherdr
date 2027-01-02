package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	MinUISize       = 10
	MaxUISize       = 20
	MinTerminalSize = 6
	MaxTerminalSize = 72
)

type Fonts struct {
	UIFamily            string  `json:"ui_font_family"`
	UISize              float32 `json:"ui_font_size"`
	UIWeight            int     `json:"ui_font_weight"`
	TerminalFamily      string  `json:"font_family"`
	TerminalFallback    string  `json:"font_fallback"`
	TerminalSize        float32 `json:"font_size"`
	TerminalWeight      int     `json:"font_weight"`
	TerminalFeatures    string  `json:"font_features"`
	TerminalAntialiased bool    `json:"font_antialiased"`
	TerminalThicken     bool    `json:"font_thicken"`
}

func DefaultFonts() Fonts {
	return Fonts{UISize: 13, UIWeight: 400, TerminalSize: 14, TerminalWeight: 400}
}

func ValidWeight(weight int) bool {
	return weight >= 100 && weight <= 900
}

var featureTag = regexp.MustCompile(`^[a-zA-Z0-9]{4}$`)
var ErrFontFeatures = errors.New("Use comma-separated font features like ss01, -calt, cv05=2.")

func ParseFontFeatures(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var features []string
	for item := range strings.SplitSeq(value, ",") {
		tag, setting, assigned := strings.Cut(strings.TrimSpace(item), "=")
		if assigned {
			tag, setting = strings.TrimSpace(tag), strings.TrimSpace(setting)
			if _, err := strconv.ParseUint(setting, 10, 32); err != nil {
				return features, ErrFontFeatures
			}
		} else if strings.HasPrefix(tag, "-") {
			tag, setting = tag[1:], "0"
		} else {
			tag = strings.TrimPrefix(tag, "+")
		}
		if !featureTag.MatchString(tag) {
			return features, ErrFontFeatures
		}
		if setting != "" {
			tag += "=" + setting
		}
		features = append(features, tag)
	}
	return features, nil
}

func (f Fonts) valid() bool {
	return f.UISize >= MinUISize && f.UISize <= MaxUISize && ValidWeight(f.UIWeight) &&
		f.TerminalSize >= MinTerminalSize && f.TerminalSize <= MaxTerminalSize && ValidWeight(f.TerminalWeight)
}

func validTheme(theme string) bool {
	return theme == "system" || theme == "light" || theme == "dark"
}

type TerminalTheme struct {
	Light string `json:"light"`
	Dark  string `json:"dark"`
}

type Sound struct {
	Enabled bool   `json:"enabled"`
	Path    string `json:"path"`
}

type Sounds struct {
	Done    Sound `json:"done"`
	Blocked Sound `json:"blocked"`
	Volume  int   `json:"volume"`
}

func DefaultSounds() Sounds {
	return Sounds{Done: Sound{Enabled: true}, Blocked: Sound{Enabled: true}, Volume: 100}
}

type Config struct {
	Sounds        Sounds        `json:"sounds"`
	Theme         string        `json:"theme"`
	TerminalTheme TerminalTheme `json:"terminal_theme"`
	HC            string        `json:"hc"`
	SSH           string        `json:"ssh"`
	Fonts
	ClipboardWrite        bool `json:"clipboard_write"`
	TerminalNotifications bool `json:"terminal_notifications"`
	History               int  `json:"history"`
	RefreshSeconds        int  `json:"refresh_seconds"`
}

func configPath() (string, error) {
	root := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(root) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, ".config")
	}
	dir := filepath.Join(root, "myherdr")
	return filepath.Join(dir, "config.json"), nil
}

func ThemesDir() (string, error) {
	p, err := configPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "themes"), nil
}

func Load() (Config, error) {
	cfg := Config{Theme: "system", Fonts: DefaultFonts(), Sounds: DefaultSounds(), History: 2000, RefreshSeconds: 10}
	path, err := configPath()
	if err != nil {
		return cfg, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		data, err = json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return cfg, err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return cfg, err
		}
		_, err = f.Write(append(data, '\n'))
		closeErr := f.Close()
		return cfg, errors.Join(err, closeErr)
	}
	if err != nil {
		return cfg, err
	}
	if err = json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	cfg.Sounds.Volume = min(100, max(0, cfg.Sounds.Volume))
	if !validTheme(cfg.Theme) {
		return cfg, fmt.Errorf("theme in %s must be system, light, or dark", path)
	}
	if cfg.HC == "hc" {
		cfg.HC = ""
	}
	if _, err := ParseFontFeatures(cfg.TerminalFeatures); err != nil {
		return cfg, fmt.Errorf("font_features in %s: %w", path, err)
	}
	if !cfg.Fonts.valid() || cfg.History < 0 || cfg.History > 100000 || cfg.RefreshSeconds < 1 || cfg.RefreshSeconds > 86400 || strings.HasPrefix(cfg.SSH, "-") || strings.ContainsAny(cfg.SSH, " \t\r\n") {
		return cfg, fmt.Errorf("invalid SSH target, font size, font weight, history limit, or refresh interval in %s", path)
	}
	return cfg, nil
}

func SaveSettings(fonts Fonts, hc, theme string, terminalTheme TerminalTheme, terminalNotifications bool, sounds Sounds) error {
	if !validTheme(theme) {
		return errors.New("invalid appearance setting")
	}
	if _, err := ParseFontFeatures(fonts.TerminalFeatures); err != nil {
		return err
	}
	if !fonts.valid() {
		return errors.New("invalid font size or weight")
	}
	path, err := configPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errors.New("configuration must be a JSON object")
	}
	patch, err := json.Marshal(struct {
		Fonts
		HC                    string        `json:"hc"`
		Theme                 string        `json:"theme"`
		TerminalTheme         TerminalTheme `json:"terminal_theme"`
		TerminalNotifications bool          `json:"terminal_notifications"`
		Sounds                Sounds        `json:"sounds"`
	}{fonts, hc, theme, terminalTheme, terminalNotifications, sounds})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(patch, &fields); err != nil {
		return err
	}
	data, err = json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

func SidebarPath() (string, error) {
	p, err := configPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "sidebar.json"), nil
}

func SaveSidebar(state any) error {
	path, err := SidebarPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(append(data, '\n'))
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
