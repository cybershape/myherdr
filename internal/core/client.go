package core

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"myherdr/internal/core/protocol"
)

type Client struct {
	HC  string
	SSH string
}

func (c Client) List(ctx context.Context) (Inventory, error) {
	var list Inventory
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	w, err := c.connect(ctx, "terminal.list", struct{}{}, &list)
	if err != nil {
		return Inventory{}, err
	}
	timer := time.AfterFunc(3*time.Second, cancel)
	defer timer.Stop()
	list.Spaces = make(map[string][]Space)
	for _, machine := range append([]Machine{{State: "connected"}}, list.Machines...) {
		if machine.Temporary || machine.State != "connected" || ctx.Err() != nil {
			continue
		}
		if spaces, err := readSpaces(w, machine.Name); err == nil {
			list.Spaces[machine.Name] = spaces
		}
	}
	return list, nil
}

func (c Client) AddMachine(ctx context.Context, target, name string) (Machine, error) {
	params := map[string]string{"target": target}
	if name != "" {
		params["name"] = name
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var machine Machine
	if _, err := c.connect(ctx, "machine.add", params, &machine); err != nil {
		if ctx.Err() != nil {
			return Machine{}, fmt.Errorf("machine.add: %w", ctx.Err())
		}
		return Machine{}, err
	}
	if machine.Name == "" {
		return Machine{}, errors.New("Core did not return a machine name")
	}
	return machine, nil
}

func (c Client) RenameMachine(ctx context.Context, name, newName string) (Machine, error) {
	var machine Machine
	params := map[string]string{"machine": name, "new_name": newName}
	if err := c.call(ctx, "machine.rename", params, &machine); err != nil {
		return Machine{}, err
	}
	if machine.Name == "" {
		return Machine{}, errors.New("Core did not return a machine name")
	}
	return machine, nil
}

func (c Client) RemoveMachine(ctx context.Context, name string) error {
	var result struct{ Removed string }
	if err := c.call(ctx, "machine.rm", map[string]string{"machine": name}, &result); err != nil {
		return err
	}
	if result.Removed == "" {
		return errors.New("Core did not return a removed machine")
	}
	return nil
}

func (c Client) MarkSeen(ctx context.Context, address string, turn uint64) error {
	return c.call(ctx, "terminal.label", map[string]any{
		"terminal": address,
		"labels":   map[string]string{"herdr.seen": fmt.Sprint(turn)},
	}, nil)
}

func (c Client) Run(ctx context.Context, host string) (Session, error) {
	return c.RunIn(ctx, host, "", "")
}

func (c Client) RunIn(ctx context.Context, host, cwd, space string) (Session, error) {
	return c.RunInTab(ctx, host, cwd, space, "")
}

func herdrLabels(host, space, tab string) map[string]string {
	localID := func(id string) string {
		if host != "" {
			id = strings.TrimPrefix(id, host+"/")
		}
		if id == "" {
			var value [8]byte
			rand.Read(value[:])
			return fmt.Sprintf("my-%x", value)
		}
		return id
	}
	return map[string]string{"herdr.space": localID(space), "herdr.tab": localID(tab)}
}

func (c Client) RunInTab(ctx context.Context, host, cwd, space, tab string) (Session, error) {
	labels := herdrLabels(host, space, tab)
	labels["myherdr.space"] = labels["herdr.space"]
	params := map[string]any{"no_parent": true, "wait": false, "keep": true, "labels": labels}
	if cwd != "" {
		params["cwd"] = cwd
	}
	if host != "" {
		params["on"] = host
	}
	var item Session
	if err := c.call(ctx, "terminal.run", params, &item); err != nil {
		return Session{}, err
	}
	if item.Address == "" {
		return Session{}, errors.New("Core did not return a session address")
	}
	if item.Labels == nil {
		item.Labels = labels
	}
	return item, nil
}

func ResolveHC(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "hc" {
		if home, err := os.UserHomeDir(); err == nil {
			if path, err := exec.LookPath(filepath.Join(home, ".local", "bin", "hc")); err == nil {
				return path, nil
			}
		}
		if path, err := exec.LookPath("hc"); err == nil {
			return path, nil
		}
		return "", errors.New("hc was not found in ~/.local/bin or PATH. Set its path in Settings.")
	}
	if strings.HasPrefix(value, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		value = filepath.Join(home, value[2:])
	}
	path, err := exec.LookPath(value)
	if err != nil {
		return "", fmt.Errorf("hc path does not exist or is not executable: %s", value)
	}
	return path, nil
}

func (c Client) command(ctx context.Context, args ...string) *exec.Cmd {
	if c.SSH != "" {
		return exec.CommandContext(ctx, "ssh", append([]string{"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6", "--", c.SSH, "hc"}, args...)...)
	}
	return exec.CommandContext(ctx, c.HC, args...)
}

func (c Client) open(ctx context.Context) (*protocol.Wire, error) {
	if c.SSH == "" {
		path, err := ResolveHC(c.HC)
		if err != nil {
			return nil, err
		}
		c.HC = path
	}
	status, err := c.command(ctx, "server", "status", "--json").Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("could not connect to Core: %w", err)
	}
	var server struct{ PID int }
	if json.Unmarshal(status, &server) != nil || server.PID <= 0 {
		return nil, errors.New("herdr-core is not running")
	}
	cmd := c.command(ctx, "connect")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	go func() { <-ctx.Done(); cmd.Wait() }()
	return protocol.Open(bufio.NewReader(stdout), in)
}

func (c Client) connect(ctx context.Context, method string, params any, out any) (*protocol.Wire, error) {
	w, err := c.open(ctx)
	if err != nil {
		return nil, err
	}
	if err = w.Request(method, params, out); err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	return w, nil
}

func (c Client) call(parent context.Context, method string, params any, out any) error {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	_, err := c.connect(ctx, method, params, out)
	return err
}
