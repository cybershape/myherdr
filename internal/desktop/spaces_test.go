package desktop

import (
	"os"
	"slices"
	"testing"
	"time"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo/ui"
)

func TestGroupSpaces(t *testing.T) {
	inventory := core.Inventory{
		Spaces: map[string][]core.Space{"dev": {
			{ID: "s2", Name: "服务", Terminals: []string{"t7", "t2", "gone"}},
			{ID: "s1", Folder: "/src/app"},
		}},
		Terminals: []core.Session{
			{Address: "t1", Labels: map[string]string{"herdr.space": "s2"}},
			{Address: "dev/t4", Parent: "dev/t3"},
			{Address: "dev/t5", Parent: "t1", Labels: map[string]string{"session": "ignored"}},
			{Address: "dev/t2", Cwd: "/src/api", Labels: map[string]string{"herdr.space": "old"}},
			{Address: "dev/t3", Parent: "t6"},
			{Address: "dev/t6", Labels: map[string]string{"session": "build", "herdr.space": "s1"}},
			{Address: "dev/t7"},
			{Address: "dev/t8", Parent: "t9"},
			{Address: "dev/t9", Parent: "t8"},
			{Address: "dev/t10", Parent: "t2"},
			{Address: "dev/t11", Parent: "other/t6"},
		},
	}
	groups := groupSpaces("dev", inventory)
	if len(groups) != 3 {
		t.Fatalf("got %d groups", len(groups))
	}
	for i, want := range []struct {
		name string
		ids  []string
	}{
		{"服务", []string{"t7", "t2", "t10"}},
		{"app", []string{"t4", "t3", "t6"}},
		{"Ungrouped", []string{"t5", "t8", "t9", "t11"}},
	} {
		var ids []string
		for _, item := range groups[i].terminals {
			ids = append(ids, item.ID())
		}
		if groups[i].name != want.name || !slices.Equal(ids, want.ids) {
			t.Errorf("group %d: got %q %v, want %q %v", i, groups[i].name, ids, want.name, want.ids)
		}
	}
}

func TestSpacesWithoutDocument(t *testing.T) {
	inventory := core.Inventory{Terminals: []core.Session{
		{Address: "t1", Labels: map[string]string{"session": "ignored"}},
		{Address: "t2", Cwd: "~/src/api", Labels: map[string]string{"herdr.space": "s1"}},
		{Address: "t3", Cwd: "~/src/api", Labels: map[string]string{"herdr.space": "s2"}},
	}}
	groups := groupSpaces("", inventory)
	if len(groups) != 3 || groups[0].key.id != "s1" || groups[1].key.id != "s2" || groups[0].name != "api" || groups[2].name != "Ungrouped" {
		t.Fatal(groups)
	}
}

func TestNewSpaceDirectory(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tc := range []struct{ name, host, cwd, want string }{
		{"local", "", "", home},
		{"remote", "dev", "", ""},
		{"explicit", "", "/project", "/project"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp(config.Config{HC: os.Args[0]})
			a.refreshing = true
			v := ui.NewTester(a.view, 1100, 800)
			defer v.Close()
			defer a.shutdown()
			v.Frame()
			a.newSpace(tc.host, tc.cwd)
			deadline := time.Now().Add(8 * time.Second)
			for a.creating && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
				v.Frame()
			}
			p := a.active.Peek()
			if p == nil {
				t.Fatal("new space did not open", a.actionErr)
			}
			if p.Host() != tc.host || p.Cwd != tc.want {
				t.Fatalf("got host %q cwd %q, want %q %q", p.Host(), p.Cwd, tc.host, tc.want)
			}
		})
	}
}

func TestHerdrTerminalLabels(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	client := core.Client{HC: os.Args[0]}
	first, err := client.Run(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	space := first.Labels["herdr.space"]
	tab := first.Labels["herdr.tab"]
	if space == "" || tab == "" || !first.Keep || first.Labels["myherdr.space"] != space {
		t.Fatal(first)
	}
	a := newApp(config.Config{HC: client.HC})
	a.refreshing = true
	v := ui.NewTester(a.view, 1100, 800)
	defer v.Close()
	defer a.shutdown()
	first.Address, first.Cwd = "t1", "/project"
	a.open(first)
	v.Frame()
	v.KeyPress(ui.Cmd, ui.KeyT)
	deadline := time.Now().Add(8 * time.Second)
	for a.creating && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		v.Frame()
	}
	next := a.active.Peek()
	if next == nil || next.Address != "t2" || next.Labels["herdr.space"] != space || next.Labels["herdr.tab"] == tab || next.Cwd != "/project" {
		t.Fatal("new tab before layout sync", next, a.actionErr)
	}
	other, err := client.Run(t.Context(), "")
	if err != nil || other.Labels["herdr.space"] == space {
		t.Fatal(other, err)
	}
	remote, err := client.RunInTab(t.Context(), "dev", "/project", "dev/s1", "dev/tab")
	if err != nil || remote.Host() != "dev" || remote.Labels["herdr.space"] != "s1" || remote.Labels["herdr.tab"] != "tab" {
		t.Fatal(remote, err)
	}
}
