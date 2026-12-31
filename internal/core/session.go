package core

import (
	"encoding/json"
	"strings"
)

type Machine struct {
	ID, Name, Target, State, Why string
	Temporary, Via               bool
}

type ProgramStatus struct {
	App, State, Kind, Title, Msg string
	Progress                     *int
}

func (s *ProgramStatus) UnmarshalJSON(data []byte) error {
	*s = ProgramStatus{}
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &s.State)
	}
	type record ProgramStatus
	return json.Unmarshal(data, (*record)(s))
}

type Session struct {
	PID                       int
	State                     string
	Turn                      uint64
	Keep                      bool
	Status                    ProgramStatus
	Records                   map[string]ProgramStatus
	ReportedDir               string `json:"-"`
	Address, Name, Title, Cwd string
	Parent                    string
	Labels                    map[string]string
	Argv                      []string
	Foreground                struct{ Name, Cwd string }
}

type Inventory struct {
	Machines  []Machine
	Terminals []Session
	Spaces    map[string][]Space `json:"-"`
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
	if s.ReportedDir != "" {
		return s.ReportedDir
	}
	if s.Foreground.Cwd != "" {
		return s.Foreground.Cwd
	}
	return s.Cwd
}
