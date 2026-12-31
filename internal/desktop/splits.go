package desktop

import (
	"slices"

	"myherdr/internal/core"
)

func (a *app) splitPane(axis string) {
	p := a.active.Peek()
	if p == nil || p.disconnected || p.lost || a.unavailable[p.Host()] {
		return
	}
	if a.creating || a.settingsOpen.Peek() || a.spaceDialogOpen.Peek() {
		return
	}
	var space string
	for _, g := range groupSpaces(p.Host(), a.inventory) {
		if slices.ContainsFunc(g.terminals, func(s core.Session) bool { return s.Address == p.Address }) {
			space = g.key.id
			break
		}
	}
	a.startTerminal(p.Host(), p.Directory(), space, func(item core.Session) {
		if a.find(p.Address) != p || item.Host() != p.Host() {
			return
		}
		if !slices.ContainsFunc(a.inventory.Terminals, func(s core.Session) bool { return s.Address == item.Address }) {
			a.inventory.Terminals = append(a.inventory.Terminals, item)
		}
		anchor, root := a.splitRoot(p.Host(), p.ID())
		pair := core.Pane{Type: axis, Children: []core.Pane{terminalLeaf(p.ID()), terminalLeaf(item.ID())}}
		if a.side.Splits == nil {
			a.side.Splits = make(map[string]core.Pane)
		}
		a.side.Splits[paneAddress(p.Host(), anchor)] = replaceLeaf(root, p.ID(), pair)
		a.saveSidebar()
		a.syncTabs()
		if next := a.find(item.Address); next != nil && a.active.Peek() == p {
			a.activate(next)
		}
	})
}

func terminalLeaf(id string) core.Pane {
	var leaf core.Pane
	leaf.Content.Terminal = id
	return leaf
}

func replaceLeaf(node core.Pane, id string, replacement core.Pane) core.Pane {
	if node.Content.Terminal == id {
		replacement.ID, replacement.Size, replacement.Min, replacement.Max = node.ID, node.Size, node.Min, node.Max
		return replacement
	}
	for i, child := range node.Children {
		if containsPane(child, id) {
			node.Children = slices.Clone(node.Children)
			node.Children[i] = replaceLeaf(child, id, replacement)
			break
		}
	}
	return node
}

func (a *app) splitRoot(host, id string) (string, core.Pane) {
	for address, root := range a.side.Splits {
		anchor := core.Session{Address: address}
		if anchor.Host() == host && (anchor.ID() == id || containsPane(root, id)) {
			return anchor.ID(), root
		}
	}
	return id, terminalLeaf(id)
}

func (a *app) withSplits(host string, spec core.SpaceTab) core.SpaceTab {
	for _, id := range spec.Terminals {
		if root, ok := a.side.Splits[paneAddress(host, id)]; ok {
			spec.Root = replaceLeaf(spec.Root, id, root)
			spec.Terminals = spec.Root.Terminals()
		}
	}
	return spec
}

func (a *app) pruneSplits() {
	changed := false
	for address, root := range a.side.Splits {
		anchor := core.Session{Address: address}
		gone := func(id string) bool { return a.finished[paneAddress(anchor.Host(), id)] }
		if !slices.ContainsFunc(root.Terminals(), gone) {
			continue
		}
		changed = true
		kept, ok := prunePane(root, gone)
		if !ok || kept.Content.Terminal == anchor.ID() {
			delete(a.side.Splits, address)
		} else {
			a.side.Splits[address] = kept
		}
	}
	if changed {
		a.saveSidebar()
	}
}
