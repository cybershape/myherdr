package core

import "myherdr/internal/core/protocol"

type SpaceTab struct {
	ID, Name  string
	Root      Pane
	Terminals []string
}

type Space struct {
	Tabs             []SpaceTab
	ID, Name, Folder string
	Terminals        []string
}

type Pane struct {
	ID, Type, Active string
	Hidden           bool
	Size             struct{ Weight, Px float32 }
	Min, Max         float32
	Gap              *float32
	Content          struct{ Terminal, Mod string }
	Children         []Pane
}

func (p Pane) Terminals() []string { return p.terminals(nil) }

func (p Pane) terminals(ids []string) []string {
	if p.Hidden {
		return ids
	}
	if p.Content.Terminal != "" {
		ids = append(ids, p.Content.Terminal)
	}
	for _, child := range p.Children {
		ids = child.terminals(ids)
	}
	return ids
}

func readSpaces(w *protocol.Wire, host string) ([]Space, error) {
	params := map[string]string{"name": "herdr-app"}
	if host != "" {
		params["on"] = host
	}
	var result struct {
		Value struct {
			Spaces []struct {
				ID, Name, Folder string
				Tabs             []struct {
					ID, Name string
					Root     Pane
				}
			}
		}
	}
	if err := w.Request("doc.get", params, &result); err != nil {
		return nil, err
	}
	var spaces []Space
	for _, item := range result.Value.Spaces {
		if item.ID == "" {
			continue
		}
		space := Space{ID: item.ID, Name: item.Name, Folder: item.Folder}
		for _, tab := range item.Tabs {
			ids := tab.Root.Terminals()
			space.Tabs = append(space.Tabs, SpaceTab{ID: tab.ID, Name: tab.Name, Root: tab.Root, Terminals: ids})
			space.Terminals = append(space.Terminals, ids...)
		}
		spaces = append(spaces, space)
	}
	return spaces, nil
}
