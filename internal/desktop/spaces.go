package desktop

import (
	"path"
	"slices"
	"strings"

	"myherdr/internal/core"
)

type spaceKey struct {
	host, id string
}

type spaceGroup struct {
	key       spaceKey
	name      string
	terminals []core.Session
	tabs      []core.SpaceTab
	folder    string
	named     bool
}

func groupSpaces(host string, inventory core.Inventory, folders map[string]string) []spaceGroup {
	byID := make(map[string]core.Session)
	for _, item := range inventory.Terminals {
		if item.Host() == host {
			byID[item.ID()] = item
		}
	}

	owners := make(map[string]string)
	var groups []spaceGroup
	indices := make(map[string]int)
	for _, space := range inventory.Spaces[host] {
		group := spaceGroup{key: spaceKey{host, space.ID}, name: space.Name, tabs: space.Tabs, folder: space.Folder, named: space.Name != ""}
		for _, id := range space.Terminals {
			item, live := byID[id]
			if live && owners[id] == "" {
				owners[id] = space.ID
				delete(byID, id)
				group.terminals = append(group.terminals, item)
			}
		}
		indices[space.ID] = len(groups)
		groups = append(groups, group)
	}

	var resolve func(string) string
	resolve = func(id string) string {
		if space, ok := owners[id]; ok {
			return space
		}
		item := byID[id]
		owners[id] = strings.TrimSpace(item.Labels["herdr.space"])
		if owners[id] == "" {
			owners[id] = item.Labels["myherdr.space"]
		}
		if owners[id] == "" && item.Parent != "" {
			parent := core.Session{Address: item.Parent}
			if parent.Host() == "" || parent.Host() == host {
				owners[id] = resolve(parent.ID())
			}
		}
		return owners[id]
	}
	var ungrouped []core.Session
	for _, item := range inventory.Terminals {
		if _, remaining := byID[item.ID()]; item.Host() != host || !remaining {
			continue
		}
		if space := resolve(item.ID()); space == "" {
			ungrouped = append(ungrouped, item)
		} else {
			i, ok := indices[space]
			if !ok {
				i = len(groups)
				indices[space] = i
				groups = append(groups, spaceGroup{key: spaceKey{host, space}})
			}
			groups[i].terminals = append(groups[i].terminals, item)
		}
	}
	for i := range groups {
		group := &groups[i]
		for _, item := range group.terminals {
			if dir := item.Directory(); dir != "" {
				group.folder = dir
				break
			}
		}
		if group.folder == "" {
			group.folder = folders[group.key.String()]
		}
		if group.name != "" {
			continue
		}
		group.name = group.key.id
		if group.folder != "" {
			group.name = path.Base(strings.ReplaceAll(group.folder, `\`, "/"))
		}
	}
	if len(ungrouped) > 0 {
		groups = append(groups, spaceGroup{key: spaceKey{host: host}, name: "Ungrouped", terminals: ungrouped})
	}
	return groups
}

func (a *app) terminalPlacement(item core.Session) (string, string) {
	host := item.Host()
	anchor, root := a.splitRoot(host, item.ID())
	for _, space := range a.inventory.Spaces[host] {
		for _, tab := range space.Tabs {
			if slices.Contains(tab.Terminals, anchor) || slices.Contains(tab.Terminals, item.ID()) {
				return space.ID, tab.ID
			}
		}
	}
	if space := item.Labels["herdr.space"]; space != "" {
		return space, item.Labels["herdr.tab"]
	}
	if len(root.Children) > 0 {
		for _, other := range a.inventory.Terminals {
			if other.Host() == host && other.Labels["herdr.tab"] != "" && containsPane(root, other.ID()) {
				return other.Labels["herdr.space"], other.Labels["herdr.tab"]
			}
		}
	}
	if item.Parent != "" {
		for _, group := range groupSpaces(host, a.inventory, a.side.Folders) {
			if slices.ContainsFunc(group.terminals, func(p core.Session) bool { return p.Address == item.Address }) {
				return group.key.id, ""
			}
		}
	}
	return item.Labels["myherdr.space"], ""
}
