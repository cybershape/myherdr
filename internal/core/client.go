package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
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

func (c Client) Run(ctx context.Context, host string) (Session, error) {
	return c.RunIn(ctx, host, "", "")
}

func (c Client) RunIn(ctx context.Context, host, cwd, space string) (Session, error) {
	params := map[string]any{"no_parent": true, "wait": false, "keep": true}
	if cwd != "" {
		params["cwd"] = cwd
	}
	if space != "" {
		params["labels"] = map[string]string{"myherdr.space": space}
	}
	if host != "" {
		params["on"] = host
	}
	var item Session
	if err := c.call(ctx, "terminal.run", params, &item); err != nil {
		return Session{}, err
	}
	if item.Address == "" {
		return Session{}, errors.New("Core 未返回会话地址")
	}
	return item, nil
}

func (c Client) command(ctx context.Context, args ...string) *exec.Cmd {
	if c.SSH != "" {
		return exec.CommandContext(ctx, "ssh", append([]string{"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6", "--", c.SSH, "hc"}, args...)...)
	}
	return exec.CommandContext(ctx, c.HC, args...)
}

func (c Client) connect(ctx context.Context, method string, params any, out any) (*protocol.Wire, error) {
	status, err := c.command(ctx, "server", "status", "--json").Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("无法连接已有 Core: %w", err)
	}
	var server struct{ PID int }
	if json.Unmarshal(status, &server) != nil || server.PID <= 0 {
		return nil, errors.New("未检测到运行中的 herdr-core")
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
	w := protocol.New(bufio.NewReader(stdout), in)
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
