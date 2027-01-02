package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"time"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo/ui"
)

type location struct{ host, folder string }

const (
	spinnerComet uint8 = iota + 1
	spinnerLoop
	spinnerBlocks
	spinnerEclipse
	spinnerAtom
	spinnerWave
	spinnerTrace
	spinnerRadar
	spinnerSlide
	spinnerCount = spinnerSlide
)

type agentTime struct {
	State   string
	Since   time.Time
	Spinner uint8 `json:",omitempty"`
}

const defaultSidebarWidth = 340

type sidebarState struct {
	Width            float32
	Splits           map[string]core.Pane `json:",omitempty"`
	Folded, Closed   map[string]bool
	Names            map[string]string
	Folders          map[string]string `json:",omitempty"`
	Order            map[string][]string
	Machines         []string
	MachineIcons     map[string]string `json:",omitempty"`
	Colors           map[string]int
	Times            map[string]agentTime
	LastSpinner      uint8 `json:",omitempty"`
	GuardOff, Hidden bool
}

func newSidebarState() sidebarState {
	return sidebarState{
		Width:  defaultSidebarWidth,
		Folded: map[string]bool{}, Closed: map[string]bool{},
		Names: map[string]string{}, Folders: map[string]string{}, Order: map[string][]string{},
		Colors: map[string]int{}, Times: map[string]agentTime{},
	}
}
func (k spaceKey) String() string { return k.host + "/" + k.id }

func (a *app) loadSidebar() {
	p, err := config.SidebarPath()
	var b []byte
	if err == nil {
		b, err = os.ReadFile(p)
	}
	state := newSidebarState()
	if err == nil {
		err = json.Unmarshal(b, &state)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		a.actionErr = err.Error()
		return
	}
	if state.Folded == nil || state.Closed == nil || state.Names == nil || state.Folders == nil || state.Order == nil || state.Colors == nil || state.Times == nil {
		a.actionErr = "Invalid sidebar state"
		return
	}
	a.side = state
	a.sidebarHidden.Set(state.Hidden)
	a.persist = true
}
func (a *app) saveSidebar() {
	if a.persist {
		if err := config.SaveSidebar(a.side); err != nil {
			a.actionErr = err.Error()
		}
	}
}
func (a *app) sideChanged() { a.saveSidebar(); a.changed() }
func (a *app) toggleSidebar() {
	a.side.Hidden = !a.side.Hidden
	a.sidebarHidden.Set(a.side.Hidden)
	a.sideChanged()
}
func (a *app) fold(key string) {
	if a.side.Folded[key] {
		delete(a.side.Folded, key)
	} else {
		a.side.Folded[key] = true
	}
	a.sideChanged()
}
func (a *app) moveSpace(src, dst spaceKey) {
	if src.host != dst.host || src == dst {
		return
	}
	var ids []string
	for _, w := range a.spaceOrder {
		if w.key.host == src.host {
			ids = append(ids, w.key.id)
		}
	}
	from, to := slices.Index(ids, src.id), slices.Index(ids, dst.id)
	if from < 0 || to < 0 {
		return
	}
	ids = slices.Delete(ids, from, from+1)
	a.side.Order[src.host] = slices.Insert(ids, to, src.id)
	a.sideChanged()
}
func (a *app) selectSpace(w *sideSpace) {
	if a.unavailable[w.key.host] || a.listErr != "" {
		return
	}
	if p := w.target(a.lastTab[w.key]); p.Address != "" {
		a.open(p)
		return
	}
	if w.count == 0 {
		a.createIn(w.key.host, w.folder, w.key.id)
	}
}
func (a *app) reveal(w *sideSpace, parent *sideSpace, addr string) {
	if addr == "" {
		return
	}
	for _, p := range w.terminals {
		if p.Address == addr {
			a.lastTab[w.key] = addr
			if a.lastSpace != w.key {
				a.lastSpace = w.key
				if a.unavailable[w.key.host] {
					delete(a.side.Folded, "away")
				}
				for _, key := range []string{"machine/" + w.key.host, "space/" + w.key.String()} {
					delete(a.side.Folded, key)
				}
				if parent != nil {
					delete(a.side.Folded, "space/"+parent.key.String())
					delete(a.side.Folded, "repo/"+w.key.host+"/"+w.repo.Common)
				}
			}
			return
		}
	}
}

func (a *app) refreshRepos() {
	if a.checkingRepos {
		return
	}
	now := time.Now()
	var pending []location
	hosts := []string{""}
	for _, m := range a.inventory.Machines {
		if m.State == "connected" && !m.Temporary {
			hosts = append(hosts, m.Name)
		}
	}
	for _, host := range hosts {
		for _, g := range groupSpaces(host, a.inventory, a.side.Folders) {
			loc := location{host, g.folder}
			if g.key.id == "" || g.folder == "" || g.folder == "~" || now.Sub(a.checkedRepos[loc]) < time.Minute {
				continue
			}
			a.checkedRepos[loc] = now
			pending = append(pending, loc)
		}
	}
	if len(pending) == 0 {
		return
	}
	a.checkingRepos = true
	client := a.client
	go func() {
		for _, loc := range pending {
			if a.ctx.Err() != nil {
				return
			}
			repo, err := client.Repository(a.ctx, loc.host, loc.folder)
			a.post(func() {
				if a.ctx.Err() == nil && err == nil && a.repos[loc] != repo {
					a.repos[loc] = repo
					a.changed()
				}
			})
		}
		a.post(func() { a.checkingRepos = false })
	}()
}

func (a *app) restoreSpaceFolders(finishedDirs map[string]string) bool {
	changed := false
	for host, spaces := range a.inventory.Spaces {
		for _, space := range spaces {
			key := spaceKey{host, space.ID}.String()
			if space.Folder != "" || a.side.Folders[key] != "" {
				continue
			}
			for _, id := range space.Terminals {
				if dir := finishedDirs[paneAddress(host, id)]; dir != "" {
					a.side.Folders[key] = dir
					changed = true
					break
				}
			}
		}
	}
	return changed
}

func (a *app) rememberSpaceFolders(host string) bool {
	changed := false
	for _, g := range groupSpaces(host, a.inventory, nil) {
		if g.key.id == "" || len(g.terminals) == 0 || g.folder == "" {
			continue
		}
		key := g.key.String()
		if a.side.Folders[key] != g.folder {
			a.side.Folders[key] = g.folder
			changed = true
		}
	}
	return changed
}

func (a *app) updateSidebar() {
	now := time.Now()
	changed := false
	busy := 0
	for _, p := range a.inventory.Terminals {
		st := a.program(p).State
		stamp := a.side.Times[p.Address]
		if st == "" {
			if stamp.State == "working" {
				delete(a.side.Times, p.Address)
				changed = true
			}
			continue
		}
		if st == "working" && a.client.SSH == "" && p.Host() == "" && p.State == "live" {
			busy++
		}
		if st == "done" {
			st = "idle"
		}
		if stamp.State != st {
			stamp = agentTime{State: st, Since: now}
		} else if st != "working" || stamp.Spinner != 0 {
			continue
		}
		if st == "working" {
			a.side.LastSpinner = a.side.LastSpinner%spinnerCount + 1
			stamp.Spinner = a.side.LastSpinner
		}
		a.side.Times[p.Address] = stamp
		changed = true
	}
	if changed {
		for id, stamp := range a.side.Times {
			if _, exists := a.attention[id]; !exists && now.Sub(stamp.Since) > 30*24*time.Hour {
				delete(a.side.Times, id)
			}
		}
		a.saveSidebar()
	}
	a.busy = busy
	a.updateGuard()
}
func (a *app) updateGuard() {
	if !a.persist || runtime.GOOS != "darwin" {
		return
	}
	if a.guardTimer != nil && a.busy == 0 && !a.side.GuardOff {
		return
	}
	if a.guardTimer != nil {
		a.guardTimer.Stop()
		a.guardTimer = nil
	}
	if a.side.GuardOff {
		a.stopGuard()
		return
	}
	if a.busy == 0 {
		if a.guardCancel != nil {
			a.guardTimer = time.AfterFunc(3*time.Second, func() {
				a.post(func() {
					if a.busy == 0 {
						a.guardTimer = nil
						a.stopGuard()
						a.changed()
					}
				})
			})
		}
		return
	}
	if a.guardCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	cmd := exec.CommandContext(ctx, "/usr/bin/caffeinate", "-i", "-w", fmt.Sprint(os.Getpid()))
	if err := cmd.Start(); err != nil {
		cancel()
		a.actionErr = err.Error()
		return
	}
	a.guardCancel = cancel
	go func() {
		err := cmd.Wait()
		if ctx.Err() == nil {
			a.post(func() {
				if ctx.Err() == nil {
					a.guardCancel = nil
					if err != nil {
						a.actionErr = err.Error()
					}
					a.changed()
				}
			})
		}
	}()
}
func (a *app) stopGuard() {
	if a.guardCancel != nil {
		a.guardCancel()
		a.guardCancel = nil
	}
}

func (a *app) openRow(row *sideTab) {
	if p := a.find(row.lead.Address); p != nil && len(row.panes) > 1 {
		a.open(p.owner.current.Session)
		return
	}
	a.open(row.lead)
}

func (a *app) cycleRow(delta int) {
	n := len(a.rowOrder)
	if n == 0 {
		return
	}
	idx := -1
	if delta < 0 {
		idx = 0
	}
	if active := a.active.Peek(); active != nil {
		for i, row := range a.rowOrder {
			if row.contains(active.Address) {
				idx = i
				break
			}
		}
	}
	for range n {
		idx = (idx + n + delta) % n
		row := a.rowOrder[idx]
		if !a.unavailable[row.lead.Host()] {
			a.openRow(row)
			return
		}
	}
}

func (a *app) sidebarShortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyB, a.toggleSidebar)
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { a.newSpace(a.currentHost(), "") })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyBracketRight, func() { a.cycleRow(1) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyBracketLeft, func() { a.cycleRow(-1) })
	ui.Shortcut(ui.Alt, ui.Key0, func() {
		if a.numberTimer != nil {
			a.numberTimer.Stop()
		}
		a.showNumbers.Set(true)
		a.numberTimer = time.AfterFunc(3*time.Second, func() {
			if a.ctx.Err() == nil {
				a.post(func() { a.showNumbers.Set(false) })
			}
		})
	})
	for i, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		ui.Shortcut(ui.Ctrl, key, func() {
			if i < len(a.spaceOrder) {
				a.selectSpace(a.spaceOrder[i])
			}
		})
		ui.Shortcut(ui.Cmd, key, func() {
			if i < len(a.agentOrder) {
				a.open(a.agentOrder[i])
				a.showNumbers.Set(false)
			}
		})
	}
}
