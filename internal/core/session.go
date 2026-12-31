package core

import "strings"

type Machine struct{ Name, State, Why string }

type Session struct {
	Address, Name, Title, Cwd string
	Argv                      []string
	Foreground                struct{ Name, Cwd string }
}

type Inventory struct {
	Machines  []Machine
	Terminals []Session
}

func (s Session) Host() string {
	if name, _, ok := strings.Cut(s.Address, "/"); ok {
		return name
	}
	return ""
}

func (s Session) ID() string {
	if _, id, ok := strings.Cut(s.Address, "/"); ok {
		return id
	}
	return s.Address
}

func (s Session) Directory() string {
	if s.Foreground.Cwd != "" {
		return s.Foreground.Cwd
	}
	return s.Cwd
}
