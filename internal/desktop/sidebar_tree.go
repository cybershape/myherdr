package desktop

import (
	"path"
	"slices"
	"strings"
	"unicode"

	"myherdr/internal/core"
)

type sideTab struct {
	lead          core.Session
	panes         []core.Session
	title, state  string
	spinner       uint8
	agents, index int
	children      []*sideTab
}

func (t *sideTab) contains(address string) bool {
	return slices.ContainsFunc(t.panes, func(p core.Session) bool { return p.Address == address })
}

func (t *sideTab) count() int {
	n := 1
	for _, k := range t.children {
		n += k.count()
	}
	return n
}

func programName(p core.Session) string {
	for _, name := range []string{p.Status.App, p.Foreground.Name, p.Name} {
		if name != "" {
			return plainText(name)
		}
	}
	if len(p.Argv) > 0 {
		return strings.TrimPrefix(path.Base(p.Argv[0]), "-")
	}
	return "Terminal"
}

func reportText(p core.Session, child bool) string {
	st := p.Status
	if strings.TrimSpace(st.Title) == "" && (child || strings.TrimSpace(st.Msg) == "") {
		var best int
		for _, r := range p.Records {
			if r.Title == "" && (child || r.Msg == "") {
				continue
			}
			score := 1
			if r.State == "working" || r.State == "blocked" {
				score++
			}
			if score > best || score == best && r.Title < st.Title {
				st, best = r, score
			}
		}
	}
	title, msg := plainText(st.Title), plainText(st.Msg)
	if child || msg == "" || title == msg {
		return title
	}
	if title == "" {
		return msg
	}
	return title + " · " + msg
}

func tabTitle(t *sideTab, name, space string, child bool) string {
	p := t.lead
	if t.agents == 1 || child {
		if desc := reportText(p, child); desc != "" {
			return desc
		}
	}
	if child && p.Name != "" {
		return plainText(p.Name)
	}
	if name != "" {
		return plainText(name)
	}
	if len(t.panes) > 1 {
		var parts []string
		for _, pane := range t.panes {
			parts = append(parts, programName(pane))
		}
		return strings.Join(parts, " | ")
	}
	if label := p.Labels["pi.session"]; label != "" {
		return plainText(label)
	}
	program := programName(p)
	title := strings.TrimLeftFunc(plainText(p.Title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	folder := path.Base(p.Directory())
	switch strings.ToLower(program) {
	case "pi":
		title = strings.TrimSuffix(strings.TrimPrefix(title, "π - "), " - "+folder)
	case "opencode":
		title = strings.TrimPrefix(title, "OC | ")
	}
	if title != "" && !strings.EqualFold(title, program) && title != p.Address && title != folder && title != space && !strings.Contains(title, "@") && !strings.Contains(title, "://") && !strings.HasPrefix(p.Title, "/") && !strings.HasPrefix(p.Title, "~") {
		return title
	}
	return program
}

func (a *app) spaceTabs(g spaceGroup) []*sideTab {
	byID := map[string]core.Session{}
	parent := map[string][]string{}
	for _, item := range g.terminals {
		if item.Name == "herdr-sleep-guard" {
			continue
		}
		byID[item.ID()] = item
		p := core.Session{Address: item.Parent}
		if p.Address != "" && (p.Host() == "" || p.Host() == g.key.host) {
			parent[p.ID()] = append(parent[p.ID()], item.ID())
		}
	}
	used := map[string]bool{}
	makeTab := func(ids []string, name string, child bool) *sideTab {
		t := &sideTab{}
		if len(a.side.Splits) > 0 {
			var expanded []string
			for _, id := range ids {
				_, root := a.splitRoot(g.key.host, id)
				expanded = append(expanded, root.Terminals()...)
			}
			ids = expanded
		}
		for _, id := range ids {
			p, ok := byID[id]
			if !ok || used[id] {
				continue
			}
			used[id] = true
			t.panes = append(t.panes, p)
			st := a.program(p).State
			if st != "" {
				t.agents++
			}
			if t.lead.Address == "" || t.agents == 1 && st != "" {
				t.lead = p
			}
			if priority(st) > priority(t.state) {
				t.state = st
				t.spinner = a.side.Times[p.Address].Spinner
			}
		}
		if len(t.panes) == 0 {
			return nil
		}
		if child && t.state == "done" {
			t.state = "idle"
		}
		t.title = tabTitle(t, name, g.name, child)
		return t
	}
	var roots []*sideTab
	for _, spec := range g.tabs {
		if t := makeTab(spec.Terminals, spec.Name, false); t != nil {
			roots = append(roots, t)
		}
	}
	var nest func(*sideTab)
	nest = func(t *sideTab) {
		for _, p := range t.panes {
			for _, id := range parent[p.ID()] {
				child := makeTab([]string{id}, "", true)
				if child == nil {
					continue
				}
				nest(child)
				t.children = append(t.children, child)
				if t.state != "" && (child.state == "blocked" || child.state == "working" && t.state == "idle") {
					t.state = child.state
					t.spinner = child.spinner
				}
			}
		}
	}
	for _, t := range roots {
		nest(t)
	}
	for _, fallback := range []bool{false, true} {
		for _, p := range g.terminals {
			if used[p.ID()] {
				continue
			}
			if !fallback {
				if _, ok := byID[(core.Session{Address: p.Parent}).ID()]; ok {
					continue
				}
			}
			ids := []string{p.ID()}
			if id := p.Labels["herdr.tab"]; id != "" {
				for _, other := range g.terminals {
					if other.Labels["herdr.tab"] == id {
						ids = append(ids, other.ID())
					}
				}
			}
			if t := makeTab(ids, "", false); t != nil {
				nest(t)
				roots = append(roots, t)
			}
		}
	}
	return roots
}

type sideSpace struct {
	spaceGroup
	rows         []*sideTab
	children     []*sideSpace
	repo         core.Repository
	index, count int
}

func (w *sideSpace) target(last string) core.Session {
	for _, p := range w.terminals {
		if p.Address == last {
			return p
		}
	}
	if len(w.rows) > 0 {
		return w.rows[0].lead
	}
	return core.Session{}
}

func (a *app) spaceTree(host string, start int) (roots, order []*sideSpace) {
	groups := groupSpaces(host, a.inventory, a.side.Folders)
	if a.unavailable[host] && len(a.lastGroups[host]) > 0 {
		groups = slices.Clone(a.lastGroups[host])
	} else if !a.unavailable[host] {
		a.lastGroups[host] = slices.Clone(groups)
	}
	custom := a.side.Order[host]
	if len(custom) > 0 {
		slices.SortStableFunc(groups, func(x, y spaceGroup) int {
			rank := func(id string) int {
				i := slices.Index(custom, id)
				if i < 0 {
					return len(custom)
				}
				return i
			}
			return rank(x.key.id) - rank(y.key.id)
		})
	}
	mains := map[string]*sideSpace{}
	var all []*sideSpace
	for _, g := range groups {
		key := g.key.String()
		if a.side.Closed[key] {
			continue
		}
		repo := a.repos[location{host, g.folder}]
		if !g.named && !repo.Linked && repo.Name != "" {
			g.name = repo.Name
		}
		if name := a.side.Names[key]; name != "" {
			g.name = name
		}
		w := &sideSpace{spaceGroup: g, rows: a.spaceTabs(g), repo: repo}
		if g.key.id != "" {
			order = append(order, w)
			w.index = start + len(order)
		}
		for _, t := range w.rows {
			w.count += t.count()
		}
		if g.key.id != "" && repo.Common != "" && !repo.Linked && mains[repo.Common] == nil {
			mains[repo.Common] = w
		}
		all = append(all, w)
	}
	for _, w := range all {
		if parent := mains[w.repo.Common]; parent != nil && w.repo.Linked && w.key.id != "" {
			parent.children = append(parent.children, w)
			parent.count += 1 + w.count
			continue
		}
		roots = append(roots, w)
	}
	return roots, order
}
