package desktop

import (
	"context"
	"log"
	"os"
	"time"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

type app struct {
	theme                 *ui.Signal[mygo.ThemeSource]
	terminalTheme         *ui.Signal[terminalTheme]
	fonts                 *ui.Signal[config.Fonts]
	settingsOpen          *ui.Signal[bool]
	clipboardWrite        bool
	terminalNotifications bool
	sounds                statusSounds
	playSound             func(*audio.Sound, int)
	history               int
	client                core.Client
	ctx                   context.Context
	cancel                context.CancelFunc
	post                  func(func())
	inventory             core.Inventory
	sidebarRuntime
	tabs                 []*tab
	active               *ui.Signal[*terminalPane]
	panes                map[string]*terminalPane
	finished             map[string]bool
	layoutRevision       *ui.Signal[int]
	revision             *ui.Signal[int]
	refreshing, creating bool
	refreshAgain         bool
	watchCtx             context.Context
	stopWatch            context.CancelFunc
	terminalRevision     uint64
	attention            map[string]attention
	seenWrites           map[string]chan struct{}
	zoom                 windowZoom
	windowActive         bool
	windowRadius         *ui.Signal[float32]
	listErr, actionErr   string
}

type sidebarRuntime struct {
	side                                        sidebarState
	numberTimer                                 *time.Timer
	persist                                     bool
	sidebarHidden, showNumbers, spaceDialogOpen *ui.Signal[bool]
	dialogSpace                                 *sideSpace
	dialogAction                                string
	spaceOrder                                  []*sideSpace
	agentOrder                                  []core.Session
	rowOrder                                    []*sideTab
	lastTab                                     map[spaceKey]string
	lastSpace                                   spaceKey
	repos                                       map[location]core.Repository
	checkedRepos                                map[location]time.Time
	checkingRepos                               bool
	busy                                        int
	guardCancel                                 context.CancelFunc
	guardTimer                                  *time.Timer
	scrollTarget                                string
	unavailable                                 map[string]bool
	lastGroups                                  map[string][]spaceGroup
}

func newApp(cfg config.Config) *app {
	ctx, cancel := context.WithCancel(context.Background())
	theme := mygo.ThemeSource(cfg.Theme)
	if theme == "" {
		theme = mygo.ThemeSystem
	}
	colors, err := loadTerminalThemes(cfg.TerminalTheme)
	if err != nil {
		log.Printf("Using default terminal colors for unavailable themes: %v", err)
	}
	sounds, err := loadStatusSounds(cfg.Sounds)
	if err != nil {
		log.Printf("Using default sounds for unavailable files: %v", err)
	}
	return &app{
		sounds:                sounds,
		terminalTheme:         ui.NewSignal(colors),
		theme:                 ui.NewSignal(theme),
		fonts:                 ui.NewSignal(cfg.Fonts),
		settingsOpen:          ui.NewSignal(false),
		clipboardWrite:        cfg.ClipboardWrite,
		terminalNotifications: cfg.TerminalNotifications,
		history:               cfg.History,
		client:                core.Client{HC: cfg.HC, SSH: cfg.SSH},
		ctx:                   ctx,
		cancel:                cancel,
		attention:             make(map[string]attention),
		seenWrites:            make(map[string]chan struct{}),
		windowActive:          true,
		windowRadius:          ui.NewSignal(float32(0)),
		sidebarRuntime: sidebarRuntime{
			side:            newSidebarState(),
			sidebarHidden:   ui.NewSignal(false),
			showNumbers:     ui.NewSignal(false),
			spaceDialogOpen: ui.NewSignal(false),
			lastTab:         map[spaceKey]string{},
			repos:           map[location]core.Repository{},
			checkedRepos:    map[location]time.Time{},
			unavailable:     map[string]bool{},
			lastGroups:      map[string][]spaceGroup{},
		},
		active:         ui.NewSignal[*terminalPane](nil),
		panes:          map[string]*terminalPane{},
		finished:       map[string]bool{},
		layoutRevision: ui.NewSignal(0),
		revision:       ui.NewSignal(0),
	}
}

func (a *app) shutdown() {
	if a.numberTimer != nil {
		a.numberTimer.Stop()
	}
	if a.guardTimer != nil {
		a.guardTimer.Stop()
	}
	a.stopGuard()
	a.saveSidebar()
	a.flushSeen()
	a.cancel()
	for _, t := range a.panes {
		t.term.Close()
	}
	a.tabs = nil
	a.panes = nil
}

func (a *app) changed() { a.revision.Set(a.revision.Peek() + 1) }

func (a *app) requestRefresh() {
	if a.refreshing {
		a.refreshAgain = true
		return
	}
	a.refresh()
}

func (a *app) refresh() {
	if a.refreshing || a.ctx.Err() != nil {
		return
	}
	a.refreshing = true
	a.watch()
	revision := a.terminalRevision
	client, ctx := a.client, a.watchCtx
	go func() {
		list, err := client.List(ctx)
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			a.refreshing = false
			if err != nil {
				a.listErr = err.Error()
			} else {
				a.listErr = ""
				if _, ok := list.Spaces[""]; !ok {
					list.Spaces[""] = a.inventory.Spaces[""]
				}
				for _, m := range list.Machines {
					_, ok := list.Spaces[m.Name]
					a.unavailable[m.Name] = m.State == "unreachable" || !ok && m.State == "connected"
					if !ok {
						list.Spaces[m.Name] = a.inventory.Spaces[m.Name]
					}
				}
				a.inventory.Machines, a.inventory.Spaces = list.Machines, list.Spaces
				if revision == a.terminalRevision {
					a.setLiveList(list)
				}
				a.syncTabs()
				a.forgetFinished()
				a.updateSidebar()
				if a.persist {
					a.refreshRepos()
				}
			}
			a.changed()
			if a.refreshAgain {
				a.refreshAgain = false
				a.refresh()
			}
		})
	}()
}

func (a *app) create(host string) {
	if t := a.active.Peek(); t != nil && t.Host() == host {
		space, _ := a.terminalPlacement(t.Session)
		a.createIn(host, t.Directory(), space)
		return
	}
	a.newSpace(host, "")
}

func (a *app) newSpace(host, cwd string) {
	if cwd == "" && host == "" && a.client.SSH == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			a.actionErr = err.Error()
			a.changed()
			return
		}
		cwd = home
	}
	a.createIn(host, cwd, "")
}
func (a *app) createIn(host, cwd, space string) {
	a.startTerminal(host, cwd, space, "", a.open)
}

func (a *app) startTerminal(host, cwd, space, tab string, opened func(core.Session)) {
	if a.creating {
		return
	}
	a.creating = true
	a.actionErr = ""
	a.changed()
	client := a.client
	go func() {
		item, err := client.RunInTab(a.ctx, host, cwd, space, tab)
		a.post(func() {
			if a.ctx.Err() != nil {
				return
			}
			a.creating = false
			if err != nil {
				a.actionErr = err.Error()
			} else {
				delete(a.side.Folded, "machine/"+host)
				if id := item.Labels["herdr.space"]; id != "" {
					delete(a.side.Closed, spaceKey{host, id}.String())
				}
				a.terminalRevision++
				if !a.finished[item.Address] && item.State != "finished" {
					opened(item)
				}
				a.requestRefresh()
			}
			a.changed()
		})
	}()
}
