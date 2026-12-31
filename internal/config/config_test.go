package config

import (
	"os"
	"path/filepath"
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
	if err = os.WriteFile(path, []byte(`{"ssh":"dev","font_size":17}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got.SSH != "dev" || got.TerminalSize != 17 || got.UISize != 13 || got.History != c.History {
		t.Fatal(got, err)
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

func TestSaveFonts(t *testing.T) {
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
	f := Fonts{UIFamily: "PingFang SC", UISize: 15, TerminalFamily: "Menlo", TerminalSize: 16.5}
	if err := SaveFonts(f); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got.Fonts != f || got.SSH != "dev" {
		t.Fatal(got, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), `"extra": 1234567890123456789`) {
		t.Fatalf("lost unknown setting: %s %v", data, err)
	}
	f.UISize = MaxUISize + 1
	if err := SaveFonts(f); err == nil {
		t.Fatal("invalid size saved")
	}
	if err := os.WriteFile(path, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SaveFonts(DefaultFonts()); err == nil {
		t.Fatal("overwrote malformed settings")
	}
}
