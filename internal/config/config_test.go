package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestConfigIsolation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HERDR_APP_HOME", filepath.Join(dir, "other"))
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "myherdr" {
		t.Fatal(entries, err)
	}
	path := filepath.Join(dir, "myherdr", "config.json")
	if err = os.WriteFile(path, []byte(`{"ssh":"dev","hc":"hc","font_size":17}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || c.Theme != "system" || got.Theme != "system" || got.SSH != "dev" || got.HC != "" || got.TerminalSize != 17 || got.UISize != 13 || got.UIWeight != 400 || got.TerminalWeight != 400 || got.History != c.History {
		t.Fatal(got, err)
	}
	if c.TerminalNotifications || got.TerminalNotifications {
		t.Fatal("terminal notifications should default to off for new and existing configurations")
	}
	if c.Sounds != DefaultSounds() || got.Sounds != DefaultSounds() || !got.Sounds.Done.Enabled || !got.Sounds.Blocked.Enabled || got.Sounds.Volume != 100 {
		t.Fatal("expected both default sounds for new and existing configurations", c.Sounds, got.Sounds)
	}
	if err = os.WriteFile(path, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(); err == nil {
		t.Fatal("accepted invalid config")
	}
	if data, _ := os.ReadFile(path); string(data) != "{" {
		t.Fatal("overwrote user's config")
	}
}

func TestFontFeatures(t *testing.T) {
	got, err := ParseFontFeatures(" ss01, +zero, -liga, calt=0, cv05 = 2 ")
	if err != nil || !slices.Equal(got, []string{"ss01", "zero", "liga=0", "calt=0", "cv05=2"}) {
		t.Fatal(got, err)
	}
	if got, err := ParseFontFeatures("  "); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	for _, input := range []string{"abc", "abcde", "liga,", "-liga=1", "cv01=", "liga=on", "cv01=-1", "cv01=4294967296"} {
		if _, err := ParseFontFeatures(input); err == nil {
			t.Errorf("accepted invalid font features %q", input)
		}
	}
}

func TestSaveSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"ssh":"dev","font_size":15,"extra":1234567890123456789}`), 0600); err != nil {
		t.Fatal(err)
	}
	themes := TerminalTheme{Light: "My Day", Dark: "My Night"}
	sounds := Sounds{Done: Sound{Enabled: true, Path: "/tmp/chime.wav"}, Volume: 45}
	f := Fonts{UIFamily: "PingFang SC", UISize: 15, UIWeight: 450, TerminalWeight: 625, TerminalFamily: "Menlo", TerminalFeatures: "ss01, -liga", TerminalFallback: "Songti SC", TerminalSize: 16.5}
	if err := SaveSettings(f, "~/tools/hc", "light", themes, true, sounds); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got.Theme != "light" || got.TerminalTheme != themes || got.Sounds != sounds || !got.TerminalNotifications || got.Fonts != f || got.HC != "~/tools/hc" || got.SSH != "dev" {
		t.Fatal(got, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), `"extra": 1234567890123456789`) {
		t.Fatalf("lost unknown setting: %s %v", data, err)
	}
	if SaveSettings(f, "", "invalid", themes, false, sounds) == nil {
		t.Fatal("invalid appearance saved")
	}
	for _, invalid := range []int{0, 99, 901} {
		bad := f
		bad.UIWeight = invalid
		if SaveSettings(bad, "", "system", themes, false, sounds) == nil {
			t.Fatalf("accepted UI weight %d", invalid)
		}
		bad = f
		bad.TerminalWeight = invalid
		if SaveSettings(bad, "", "system", themes, false, sounds) == nil {
			t.Fatalf("accepted terminal weight %d", invalid)
		}
	}
	f.UISize = MaxUISize + 1
	if err := SaveSettings(f, "~/tools/hc", "light", themes, true, sounds); err == nil {
		t.Fatal("invalid size saved")
	}
	if err := os.WriteFile(path, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SaveSettings(DefaultFonts(), "", "dark", themes, false, sounds); err == nil {
		t.Fatal("overwrote malformed settings")
	}
}
