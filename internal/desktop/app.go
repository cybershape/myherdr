package desktop

import (
	"context"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo/ui"
)

type app struct {
	fonts                *ui.Signal[config.Fonts]
	settingsOpen         *ui.Signal[bool]
	clipboardWrite       bool
	history              int
	client               core.Client
	ctx                  context.Context
	cancel               context.CancelFunc
	post                 func(func())
	inventory            core.Inventory
	collapsed            map[string]bool
	foldedSpaces         map[spaceKey]bool
	tabs                 []*tab
	active               *ui.Signal[*tab]
	revision             *ui.Signal[int]
	refreshing, creating bool
	watching             bool
	terminalRevision     uint64
	attention            map[string]attention
	windowActive         bool
	listErr, actionErr   string
	focused              ui.Element
}

func newApp(cfg config.Config) *app {
	ctx, cancel := context.WithCancel(context.Background())
	return &app{
		fonts:          ui.NewSignal(cfg.Fonts),
		settingsOpen:   ui.NewSignal(false),
		clipboardWrite: cfg.ClipboardWrite,
		history:        cfg.History,
		client:         core.Client{HC: cfg.HC, SSH: cfg.SSH},
		ctx:            ctx,
		cancel:         cancel,
		attention:      make(map[string]attention),
		windowActive:   true,
		collapsed:      make(map[string]bool),
		foldedSpaces:   make(map[spaceKey]bool),
		active:         ui.NewSignal[*tab](nil),
		revision:       ui.NewSignal(0),
	}
}

func (a *app) shutdown() {
	a.cancel()
	for _, t := range a.tabs {
		t.term.Close()
	}
	a.tabs = nil
}

func (a *app) changed() { a.revision.Set(a.revision.Peek() + 1) }

func (a *app) refresh() {
	if a.refreshing || a.ctx.Err() != nil {
		return
	}
	a.refreshing = true
	a.watch()
	revision := a.terminalRevision
	go func() {
		list, err := a.client.List(a.ctx)
		a.post(func() {
			if a.ctx.Err() != nil {
				return
			}
			a.refreshing = false
			if err != nil {
				a.listErr = err.Error()
			} else {
				a.listErr = ""
				a.inventory.Machines, a.inventory.Spaces = list.Machines, list.Spaces
				if revision == a.terminalRevision {
					a.setTerminals(list.Terminals)
				}
			}
			a.changed()
		})
	}()
}

func (a *app) create(host string) {
	if a.creating {
		return
	}
	a.creating = true
	a.actionErr = ""
	a.changed()
	go func() {
		item, err := a.client.Run(a.ctx, host)
		a.post(func() {
			if a.ctx.Err() != nil {
				return
			}
			a.creating = false
			if err != nil {
				a.actionErr = err.Error()
			} else {
				a.collapsed[host] = false
				delete(a.foldedSpaces, spaceKey{host: host})
				a.open(item)
				a.refresh()
			}
			a.changed()
		})
	}()
}
