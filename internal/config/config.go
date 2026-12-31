package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	MinUISize       = 10
	MaxUISize       = 20
	MinTerminalSize = 6
	MaxTerminalSize = 72
)

type Fonts struct {
	UIFamily         string  `json:"ui_font_family"`
	UISize           float32 `json:"ui_font_size"`
	UIWeight         int     `json:"ui_font_weight"`
	TerminalFamily   string  `json:"font_family"`
	TerminalFallback string  `json:"font_fallback"`
	TerminalSize     float32 `json:"font_size"`
	TerminalWeight   int     `json:"font_weight"`
}

func DefaultFonts() Fonts {
	return Fonts{UISize: 13, UIWeight: 400, TerminalSize: 14, TerminalWeight: 400}
}

func validWeight(weight int) bool {
	return weight >= 100 && weight <= 900 && weight%100 == 0
}

func (f Fonts) valid() bool {
	return f.UISize >= MinUISize && f.UISize <= MaxUISize && validWeight(f.UIWeight) &&
		f.TerminalSize >= MinTerminalSize && f.TerminalSize <= MaxTerminalSize && validWeight(f.TerminalWeight)
}

func validTheme(theme string) bool {
	return theme == "system" || theme == "light" || theme == "dark"
}

type Config struct {
	Theme string `json:"theme"`
	HC    string `json:"hc"`
	SSH   string `json:"ssh"`
	Fonts
	ClipboardWrite bool `json:"clipboard_write"`
	History        int  `json:"history"`
	RefreshSeconds int  `json:"refresh_seconds"`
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

func Load() (Config, error) {
	cfg := Config{Theme: "system", Fonts: DefaultFonts(), History: 2000, RefreshSeconds: 10}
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
	if !validTheme(cfg.Theme) {
		return cfg, fmt.Errorf("%s 中的 theme 必须为 system、light 或 dark", path)
	}
	if cfg.HC == "hc" {
		cfg.HC = ""
	}
	if !cfg.Fonts.valid() || cfg.History < 0 || cfg.History > 100000 || cfg.RefreshSeconds < 1 || cfg.RefreshSeconds > 86400 || strings.HasPrefix(cfg.SSH, "-") || strings.ContainsAny(cfg.SSH, " \t\r\n") {
		return cfg, fmt.Errorf("%s 中的 ssh、字号、字重、历史行数或刷新周期无效", path)
	}
	return cfg, nil
}

func SaveSettings(fonts Fonts, hc, theme string) error {
	if !validTheme(theme) {
		return errors.New("外观设置无效")
	}
	if !fonts.valid() {
		return errors.New("字号或字重无效")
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
		return errors.New("配置文件应为 JSON 对象")
	}
	patch, err := json.Marshal(struct {
		Fonts
		HC    string `json:"hc"`
		Theme string `json:"theme"`
	}{fonts, hc, theme})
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
