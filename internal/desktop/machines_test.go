package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo/ui"
)

func TestMachineSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	t.Setenv("MYHERDR_FAKE_MACHINE", filepath.Join(home, "machine.json"))
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.HC, err = os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	a.loadSidebar()
	v := ui.NewTester(a.view, 650, 400)
	defer v.Close()
	defer a.shutdown()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	wait := func(ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for a.refreshing || !ready() {
			if time.Now().After(deadline) {
				t.Fatal(v.Texts(), a.listErr, a.actionErr)
			}
			time.Sleep(10 * time.Millisecond)
			v.Frame()
		}
	}
	waitForText := func(text string) { t.Helper(); wait(func() bool { return v.HasExactText(text) }) }
	waitForTerminal := func(address string) {
		t.Helper()
		wait(func() bool {
			p := a.find(address)
			return p != nil && strings.Contains(p.term.Text(), "connected to "+address)
		})
	}
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("Show terminal notifications")
	click("Machines")
	click("Edit This computer")
	for _, key := range []string{"globe", "server.rack", "cloud", "macbook", "macmini", "macstudio", "desktopcomputer"} {
		click("Icon " + key)
	}
	click("Icon macbook")
	click("Save changes")
	if a.machineIcon(core.Machine{}) != "macbook" {
		t.Fatal(a.side.MachineIcons)
	}
	click("Add machine")
	click("Add")
	if !v.HasText("Enter a valid SSH target.") {
		t.Fatal(v.Texts())
	}
	click("SSH target")
	v.Type("invalid")
	click("Add")
	v.KeyPress(0, ui.KeyEscape)
	waitForText("machine.add: Cannot connect")
	click("SSH target")
	v.KeyPress(ui.Cmd, ui.KeyA)
	v.Type("user@host:2222")
	click("Machine name")
	v.Type("lab")
	click("Icon cloud")
	click("Add")
	waitForText("Edit lab")
	if len(a.inventory.Machines) != 1 || a.machineIcon(a.inventory.Machines[0]) != "cloud" {
		t.Fatal(a.inventory.Machines, a.side.MachineIcons)
	}
	if len(a.inventory.Terminals) != 1 {
		t.Fatal(a.inventory)
	}
	a.open(a.inventory.Terminals[0])
	waitForTerminal("lab/t1")
	if a.active.Peek() == nil || a.active.Peek().Address != "lab/t1" {
		t.Fatal("could not open lab terminal")
	}
	a.side.Names["lab/s1"] = "Work"
	a.side.Folders["lab/empty"] = "/src/api"
	a.side.Names["lab2/s1"] = "Other"
	click("Edit lab")
	click("Machine name")
	v.KeyPress(ui.Cmd, ui.KeyA)
	v.Type("staging")
	a.changed()
	v.Frame()
	click("Save changes")
	waitForText("Edit staging")
	waitForTerminal("staging/t1")
	if p := a.active.Peek(); p == nil || p.Address != "staging/t1" || a.find("staging/t1") != p || a.find("lab/t1") != nil {
		t.Fatal("active terminal did not follow machine rename")
	}
	if a.side.Folders["lab/empty"] != "" || a.side.Folders["staging/empty"] != "/src/api" {
		t.Fatal(a.side.Folders)
	}
	if a.side.Names["lab/s1"] != "" || a.side.Names["staging/s1"] != "Work" || a.side.Names["lab2/s1"] != "Other" || a.machineIcon(a.inventory.Machines[0]) != "cloud" {
		t.Fatal(a.side)
	}
	click("Edit staging")
	click("Icon globe")
	click("Save changes")
	reloaded := newApp(cfg)
	reloaded.loadSidebar()
	if reloaded.machineIcon(a.inventory.Machines[0]) != "globe" || reloaded.machineIcon(core.Machine{}) != "macbook" {
		t.Fatal(reloaded.side.MachineIcons)
	}
	reloaded.shutdown()
	click("Remove staging")
	click("Cancel")
	click("Remove staging")
	click("Remove machine")
	waitForText("Add machine")
	if a.side.Folders["staging/empty"] != "" {
		t.Fatal(a.side.Folders)
	}
	if a.active.Peek() != nil || len(a.panes) != 0 || len(a.inventory.Machines) != 0 || a.side.MachineIcons["machine-id"] != "" || a.side.Names["staging/s1"] != "" {
		t.Fatal(a.inventory.Machines, a.side)
	}
	click("General")
	click("Save")
	if !a.terminalNotifications {
		t.Fatal("lost general settings draft")
	}
}
