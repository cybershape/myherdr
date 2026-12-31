package desktop

import (
	"math"
	"slices"

	"myherdr/internal/core"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) withoutFinished(host string, spec core.SpaceTab) core.SpaceTab {
	finished := func(id string) bool { return a.finished[paneAddress(host, id)] }
	if !slices.ContainsFunc(spec.Terminals, finished) {
		return spec
	}
	spec.Terminals = slices.DeleteFunc(slices.Clone(spec.Terminals), finished)
	spec.Root, _ = prunePane(spec.Root, finished)
	return spec
}

func prunePane(node core.Pane, finished func(string) bool) (core.Pane, bool) {
	if len(node.Children) == 0 {
		return node, node.Content.Terminal == "" || !finished(node.Content.Terminal)
	}
	children := make([]core.Pane, 0, len(node.Children))
	removed := false
	for _, child := range node.Children {
		if child.Hidden {
			continue
		}
		if kept, ok := prunePane(child, finished); ok {
			children = append(children, kept)
		} else {
			removed = true
		}
	}
	if !removed {
		if len(children) > 0 {
			node.Children = children
		}
		return node, true
	}
	switch len(children) {
	case 0:
		return core.Pane{}, false
	case 1:
		only := children[0]
		only.ID, only.Size, only.Min, only.Max = node.ID, node.Size, node.Min, node.Max
		return only, true
	}
	node.Children = children
	return node, true
}

func (a *app) cyclePane(delta int) {
	active := a.active.Peek()
	if active == nil {
		return
	}
	ids := active.owner.layout.Terminals
	index := slices.Index(ids, active.ID())
	if index < 0 {
		return
	}
	for step := 1; step < len(ids); step++ {
		index = (index + delta + len(ids)) % len(ids)
		p := a.find(paneAddress(active.Host(), ids[index]))
		if p != nil && p.owner == active.owner {
			a.activate(p)
			return
		}
	}
}

func (a *app) paneView() {
	a.layoutRevision.Get()
	defer a.post(a.syncSeen)
	active := a.active.Peek()
	if active == nil {
		a.empty()
		return
	}
	group := active.owner
	a.renderPane(group, group.layout.Root, s.Of(s.Width(s.Fill), s.Height(s.Fill)))
	active.view.Focus()
}

func paneSize(p core.Pane, row bool) s.Attr {
	weight := p.Size.Weight
	if weight <= 0 {
		weight = 1
	}
	attrs := []s.Attr{s.MinWidth(0), s.MinHeight(0)}
	if p.Size.Px > 0 {
		attrs = append(attrs, s.Basis(p.Size.Px))
	} else {
		attrs = append(attrs, s.Basis(0), s.Grow(weight))
	}
	if row {
		if p.Min > 0 {
			attrs = append(attrs, s.MinWidth(p.Min))
		}
		if p.Max > 0 {
			attrs = append(attrs, s.MaxWidth(p.Max))
		}
	} else {
		if p.Min > 0 {
			attrs = append(attrs, s.MinHeight(p.Min))
		}
		if p.Max > 0 {
			attrs = append(attrs, s.MaxHeight(p.Max))
		}
	}
	return s.Of(attrs...)
}

func containsPane(p core.Pane, id string) bool {
	if p.Content.Terminal == id {
		return true
	}
	for _, child := range p.Children {
		if containsPane(child, id) {
			return true
		}
	}
	return false
}

func (p *terminalPane) renderTerminal() {
	ctx := ui.Current()
	height := ui.NewSignal(s.Fill)
	area := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center))
	area.Children(func() {
		p.view = terminal.View(p.term).Style(s.Width(s.Fill), s.Height(height), s.MaxHeight(s.Fill))
	})
	ui.AfterFrame(func() {
		row, padding, ok := p.term.RowMetrics()
		if !ok {
			return
		}
		scale := ctx.Scale().Get() * ctx.Zoom()
		pixels := func(dip float32) int { return int(math.Round(float64(dip * scale))) }
		total := pixels(area.LayoutBounds().H)
		available := total - 2*pixels(padding)
		cell := max(1, pixels(row))
		if available < cell {
			height.Set(s.Fill)
			return
		}
		height.Set(s.Px(float32(total-available%cell) / scale))
	})
}

func (a *app) renderPane(group *tab, node core.Pane, size s.Attr) {
	if node.Hidden {
		return
	}
	if node.Type == "stack" {
		var shown *core.Pane
		for i := range node.Children {
			child := &node.Children[i]
			if child.Hidden {
				continue
			}
			if containsPane(*child, group.current.ID()) {
				shown = child
				break
			}
			if shown == nil || child.ID == node.Active && node.Active != "" {
				shown = child
			}
		}
		if shown != nil {
			a.renderPane(group, *shown, size)
		}
		return
	}
	box := ui.Box().Style(size, s.Overflow(s.Clip), s.Align(s.Stretch))
	if len(node.Children) > 0 {
		row := node.Type != "column"
		axis := s.Vertical
		if row {
			axis = s.Horizontal
		}
		gap := float32(5)
		if node.Gap != nil {
			gap = max(0, *node.Gap)
		}
		box.Style(s.Direction(axis), s.Gap(gap)).Children(func() {
			for _, child := range node.Children {
				a.renderPane(group, child, paneSize(child, row))
			}
		})
		return
	}
	addr := paneAddress(group.current.Host(), node.Content.Terminal)
	p := a.find(addr)
	if p == nil || p.owner != group {
		msg := "Terminal unavailable · " + addr
		if node.Content.Mod != "" {
			msg = "Unsupported panel · " + plainText(node.Content.Mod)
		}
		box.Style(s.Align(s.Center), s.Justify(s.Center), s.Background(panel)).Children(func() { ui.Text(msg).Style(single, s.TextColor(muted)) })
		return
	}
	box.Label("Pane " + addr).OnPressInside(func() {
		if a.active.Peek() != p {
			a.activate(p)
		}
	}).Children(func() {
		if len(group.layout.Terminals) == 1 {
			p.renderTerminal()
			return
		}
		ctx := ui.Current()
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
			s.Radius(func() float32 { return a.windowRadius.Get() / ctx.Zoom() }),
			s.BorderWidth(1), s.BorderColor(func() s.Color {
				if a.active.Get() == p {
					return accent
				}
				return border
			}), s.Padding(3)).Children(p.renderTerminal)
	})
}
