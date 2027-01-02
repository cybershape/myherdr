package desktop

import (
	"context"
	"slices"
	"time"

	"myherdr/internal/core"
)

func (a *app) watch() {
	if a.watchCtx != nil {
		return
	}
	a.watchCtx, a.stopWatch = context.WithCancel(a.ctx)
	client, ctx := a.client, a.watchCtx
	go func() {
		delay := time.Second
		for ctx.Err() == nil {
			started := time.Now()
			client.Watch(ctx, func(e core.Event) {
				a.post(func() {
					if ctx.Err() == nil {
						a.onEvent(e)
					}
				})
			})
			if time.Since(started) > 15*time.Second {
				delay = time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
				delay = min(10*time.Second, 2*delay)
			}
		}
	}()
}

func (a *app) setLiveList(list core.Inventory) {
	live := a.setTerminals(list.Terminals)
	connected := map[string]bool{"": true}
	for _, m := range list.Machines {
		connected[m.Name] = m.State == "connected"
	}
	for address, root := range a.side.Splits {
		host := (core.Session{Address: address}).Host()
		if !connected[host] {
			continue
		}
		for _, id := range root.Terminals() {
			addr := paneAddress(host, id)
			if !live[addr] && a.find(addr) == nil {
				a.finished[addr] = true
			}
		}
	}
	for address, p := range a.panes {
		if !live[address] && connected[p.Host()] && !p.lost && (p.disconnected || p.State == "live") {
			a.finished[address] = true
		}
	}
}

func (a *app) setTerminals(items []core.Session) map[string]bool {
	finishedDirs := make(map[string]string)
	items = slices.DeleteFunc(items, func(item core.Session) bool {
		if item.State == "finished" {
			a.finished[item.Address] = true
			if dir := item.Directory(); dir != "" {
				finishedDirs[item.Address] = dir
			}
			return true
		}
		return false
	})
	hosts := make(map[string]bool)
	a.inventory.Terminals = items
	live := make(map[string]bool, len(items))
	for i := range items {
		item := &items[i]
		hosts[item.Host()] = true
		live[item.Address] = true
		delete(a.finished, item.Address)
		a.observe(*item)
		if t := a.find(item.Address); t != nil {
			if t.recovered(*item) {
				a.reattach(t, *item)
				continue
			}
			item.ReportedDir = t.ReportedDir
			t.Session = *item
		}
	}
	changed := len(finishedDirs) > 0 && a.restoreSpaceFolders(finishedDirs)
	for host := range hosts {
		if a.rememberSpaceFolders(host) {
			changed = true
		}
	}
	if changed {
		a.saveSidebar()
	}
	for address := range a.attention {
		if !live[address] {
			delete(a.attention, address)
		}
	}
	for _, t := range a.panes {
		if !live[t.Address] {
			t.Status, t.Records = core.ProgramStatus{}, nil
		}
	}
	return live
}

func (t *terminalPane) recovered(item core.Session) bool {
	return item.Keep && item.PID > 0 && (t.lost || t.PID > 0 && item.PID != t.PID)
}

func (a *app) syncSession(item core.Session) {
	for i := range a.inventory.Terminals {
		if a.inventory.Terminals[i].Address == item.Address {
			dir := a.inventory.Terminals[i].Directory()
			a.inventory.Terminals[i] = item
			if item.Directory() != dir && a.rememberSpaceFolders(item.Host()) {
				a.saveSidebar()
			}
			return
		}
	}
}

func (a *app) onEvent(e core.Event) {
	if e.Type == "doc" {
		a.requestRefresh()
		return
	}
	a.terminalRevision++
	if e.Type == "snapshot" {
		live := a.setTerminals(e.Terminals)
		for address, p := range a.panes {
			if !live[address] && p.Host() == "" && p.disconnected && !p.lost {
				a.finished[address] = true
			}
		}
	} else {
		a.updateSession(e.Type, e.Terminal, e.Data)
		switch e.Type {
		case "created", "record", "restarted", "labels", "foreground", "finished", "removed":
			if a.rememberSpaceFolders((core.Session{Address: e.Terminal}).Host()) {
				a.saveSidebar()
			}
		}
	}
	switch e.Type {
	case "created":
		active := a.active.Peek()
		item := core.Session{Address: e.Terminal}
		newSplit := active != nil && a.find(item.Address) == nil && !a.inLayout(item)
		a.syncTabs()
		if next := a.find(item.Address); newSplit && next != nil && next.owner == active.owner {
			a.activate(next)
		}
	case "snapshot", "record", "restarted", "finished", "removed":
		a.syncTabs()
	}
	a.updateSidebar()
	a.changed()
}

func (a *app) updateSession(kind, address string, data core.Session) {
	if address == "" {
		return
	}
	t := a.find(address)
	items := a.inventory.Terminals
	i := slices.IndexFunc(items, func(s core.Session) bool { return s.Address == address })
	if kind == "finished" || kind == "removed" || data.State == "finished" {
		if i >= 0 {
			a.inventory.Terminals = slices.Delete(items, i, i+1)
		}
		delete(a.attention, address)
		if a.side.Times[address].State == "working" {
			delete(a.side.Times, address)
			a.saveSidebar()
		}
		a.finished[address] = true
		return
	}
	var item core.Session
	if i >= 0 {
		item = items[i]
	} else if t != nil {
		item = t.Session
	}
	previous := item.Status.State
	if kind == "created" || kind == "restarted" || kind == "record" {
		delete(a.finished, address)
		data.Address = address
		data.ReportedDir = item.ReportedDir
		item = data
	} else if item.Address == "" {
		return
	}
	switch kind {
	case "status":
		item.Status, item.Records = data.Status, data.Records
	case "turn":
		item.Turn = data.Turn
	case "labels":
		item.Labels = data.Labels
	case "foreground":
		item.Foreground.Name, item.Foreground.Cwd = data.Name, data.Cwd
	case "title":
		item.Title = data.Title
	case "keep":
		item.Keep = data.Keep
	case "lost":
		item.PID = 0
		item.Status, item.Records = core.ProgramStatus{}, nil
		if t != nil {
			t.lost = true
		}
	}
	if i < 0 {
		a.inventory.Terminals = append(items, item)
	} else {
		items[i] = item
	}
	a.observe(item)
	if (i >= 0 || t != nil) && (kind == "status" || kind == "record") {
		a.soundTransition(previous, item.Status.State)
	}
	if t != nil {
		if kind == "restarted" || t.recovered(item) {
			a.reattach(t, item)
		} else {
			t.Session = item
		}
	}
}
