package core

import "myherdr/internal/core/protocol"

type Space struct {
	ID, Name, Folder string
	Terminals        []string
}

type pane struct {
	Content  struct{ Terminal string }
	Children []pane
}

func (p pane) terminals(ids []string) []string {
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
				Tabs             []struct{ Root pane }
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
			space.Terminals = tab.Root.terminals(space.Terminals)
		}
		spaces = append(spaces, space)
	}
	return spaces, nil
}
