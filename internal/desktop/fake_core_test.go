package desktop

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"myherdr/internal/core/protocol"
)

func TestMain(m *testing.M) {
	if os.Getenv("MYHERDR_FAKE_CORE") == "1" && len(os.Args) > 1 {
		switch os.Args[1] {
		case "server":
			fmt.Println(`{"pid":1}`)
			return
		case "connect":
			fakeCore()
			return
		}
	}
	os.Exit(m.Run())
}

func fakeReplay(w *protocol.Wire, cols, rows int, line string, ordered bool) {
	channel := uint32(8)
	size := func() {
		p := binary.LittleEndian.AppendUint16(nil, uint16(cols))
		p = binary.LittleEndian.AppendUint16(p, uint16(rows))
		w.Send(channel, protocol.SizeControl, append(p, 1))
	}
	paint := func(id int) {
		channel++
		if ordered {
			w.Send(0, protocol.Data, []byte(`{"id":1,"result":{"channel":9,"size_control":true}}`))
			size()
			const magenta = "\x1b_Ga=T,U=1,q=2,f=24,i=42,s=1,v=1,c=1,r=1;/wD/\x1b\\\x1b[38;5;42m\U0010eeee\u0305\u0305\x1b[0m"
			w.Send(channel, protocol.Data, []byte("\x1b[?2048h"+line+magenta+"\r\n$ "))
			return
		}
		w.Send(0, protocol.Data, fmt.Appendf(nil, `{"id":%d,"result":{"channel":%d,"terminal":{"cols":%d,"rows":%d}}}`, id, channel, cols, rows))
		var screen strings.Builder
		screen.WriteString("\x18\x1b[!p\x1b[H\x1b[2J")
		rest := line
		for len(rest) > cols {
			screen.WriteString(rest[:cols] + "\r\n")
			rest = rest[cols:]
		}
		screen.WriteString(rest + "\r\n$ ")
		w.Send(channel, protocol.Data, []byte(screen.String()))
	}
	paint(1)
	for {
		ch, kind, p, err := w.Receive()
		if err != nil {
			return
		}
		switch {
		case ch == channel && kind == protocol.Resize && len(p) == 4:
			cols, rows = int(binary.LittleEndian.Uint16(p)), int(binary.LittleEndian.Uint16(p[2:]))
			if ordered {
				size()
			}
		case ch == 0 && kind == protocol.Data:
			if ordered {
				return
			}
			var req struct {
				ID     int
				Method string
				Params struct{ Cols, Rows int }
			}
			if json.Unmarshal(p, &req) != nil || req.Method != "terminal.attach" || req.Params.Cols != cols || req.Params.Rows != rows {
				return
			}
			paint(req.ID)
		case ch == channel && kind == protocol.Data:
			if ordered && strings.Contains(string(p), "\x1b[48;") {
				w.Send(channel, protocol.Data, []byte("duplicate geometry report"))
				return
			}
			line += string(p)
			w.Send(ch, kind, p)
		}
	}
}

func fakeCore() {
	reader := bufio.NewReader(os.Stdin)
	w := protocol.New(reader, os.Stdout)
	if _, err := reader.ReadBytes('\n'); err != nil {
		return
	}
	mode := os.Getenv("MYHERDR_FAKE_SIZE_CONTROL")
	if mode == "" {
		fmt.Println(`{"result":{}}`)
	} else {
		fmt.Println(`{"result":{"features":["size_control"]}}`)
	}
	for {
		_, _, p, err := w.Receive()
		if err != nil {
			return
		}
		var req struct {
			Method string
			Params struct {
				Terminal, On, Name, Cwd string
				Target, Machine         string
				NewName                 string `json:"new_name"`
				Argv                    []string
				Labels                  map[string]string
				Cols, Rows              int
				SizeControl             bool `json:"size_control"`
				Keep                    bool
				Display                 struct{ Bg, Fg string }
			}
		}
		if json.Unmarshal(p, &req) != nil {
			return
		}
		if path := os.Getenv("MYHERDR_FAKE_MACHINE"); path != "" {
			var machine struct{ Name, Target, ID, State string }
			data, _ := os.ReadFile(path)
			json.Unmarshal(data, &machine)
			params := req.Params
			switch req.Method {
			case "terminal.list", "events.subscribe":
				result := map[string]any{}
				if machine.Name != "" {
					result["machines"] = []any{machine}
					result["terminals"] = []any{map[string]string{"address": machine.Name + "/t1", "state": "live"}}
				}
				if req.Method == "events.subscribe" {
					result["channel"] = 11
				}
				reply, _ := json.Marshal(map[string]any{"result": result})
				w.Send(0, protocol.Data, reply)
				if req.Method == "events.subscribe" {
					for {
						if _, _, _, err := w.Receive(); err != nil {
							return
						}
					}
				}
				continue
			case "doc.get":
				w.Send(0, protocol.Data, []byte(`{"result":{"value":{"spaces":[]}}}`))
				continue
			case "machine.add", "machine.rename", "machine.rm":
				if params.Machine != machine.Name || params.Target == "invalid" {
					w.Send(0, protocol.Data, []byte(`{"error":{"message":"Cannot connect"}}`))
					continue
				}
				if req.Method == "machine.rm" {
					os.Remove(path)
					w.Send(0, protocol.Data, fmt.Appendf(nil, `{"result":{"removed":%q}}`, machine.Name))
					continue
				}
				if req.Method == "machine.add" {
					machine.Name, machine.Target, machine.ID, machine.State = params.Name, params.Target, "machine-id", "connected"
				} else {
					machine.Name = params.NewName
				}
				data, _ = json.Marshal(machine)
				if os.WriteFile(path, data, 0600) != nil {
					return
				}
				w.Send(0, protocol.Data, fmt.Appendf(nil, `{"result":%s}`, data))
				continue
			}
		}
		switch req.Method {
		case "terminal.label":
			if len(req.Params.Labels) != 1 || req.Params.Labels["herdr.seen"] == "" {
				return
			}
			if path := os.Getenv("MYHERDR_FAKE_SEEN"); path != "" {
				f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
				if err != nil {
					return
				}
				fmt.Fprintln(f, req.Params.Terminal, req.Params.Labels["herdr.seen"])
				f.Close()
			}
			w.Send(0, protocol.Data, []byte(`{"result":{}}`))
		case "terminal.list":
			w.Send(0, protocol.Data, []byte(`{"result":{"machines":[{"name":"dev","state":"connected"}],"terminals":[{"address":"t1","name":"shell","cwd":"~/src/myherdr","labels":{"session":"irrelevant"}},{"address":"t2","name":"worker","parent":"t1"},{"address":"dev/t1","name":"remote","cwd":"~/projects/service","labels":{"herdr.space":"s1"}}]}}`))
		case "doc.get":
			if req.Params.Name != "herdr-app" {
				return
			}
			if doc := os.Getenv("MYHERDR_FAKE_LAYOUT"); doc != "" && req.Params.On == "" {
				w.Send(0, protocol.Data, []byte(doc))
				continue
			}
			switch req.Params.On {
			case "":
				w.Send(0, protocol.Data, []byte(`{"result":{"value":{"spaces":[{"id":"s1","name":"本地开发","tabs":[{"root":{"kind":"row","children":[{"kind":"block","content":{"terminal":"t1"}}]}}]}]}}}`))
			case "dev":
				w.Send(0, protocol.Data, []byte(`{"result":{"value":{"spaces":[{"id":"s1","name":"远程服务"}]}}}`))
			}
		case "events.subscribe":
			w.Send(0, protocol.Data, []byte(`{"result":{"seq":1,"terminals":[{"address":"t1","name":"shell","cwd":"~/src/myherdr","labels":{"session":"irrelevant"}},{"address":"t2","name":"worker","parent":"t1"},{"address":"dev/t1","name":"remote","cwd":"~/projects/service","labels":{"herdr.space":"s1"}}],"channel":11}}`))
			ch, kind, _, err := w.Receive()
			if err != nil || ch != 11 || kind != protocol.Credit {
				return
			}
			w.Send(11, protocol.Data, []byte(`{"method":"event","params":{"seq":2,"type":"status","terminal":"t2","data":{"status":{"state":"working","app":"maki","progress":0},"records":{"branch":{"state":"blocked","kind":"permission","msg":"run?"}}}}}`+"\n"))
			if os.Getenv("MYHERDR_FAKE_DROP") == "1" {
				w.Send(11, protocol.Close, nil)
				return
			}
			for {
				if _, _, _, err := w.Receive(); err != nil {
					return
				}
			}
		case "machine.exec":
			if req.Params.On != "dev" || req.Params.Cwd != "/feature" || len(req.Params.Argv) < 2 {
				return
			}
			var stdout string
			switch {
			case req.Params.Argv[1] == "list":
				stdout = `{"items":[{"branch":"feature","worktree":{"path":"/feature"}}]}`
			case req.Params.Argv[1] == "switch", req.Params.Argv[1] == "remove":
			case len(req.Params.Argv) > 2 && req.Params.Argv[2] == "rev-parse":
				stdout = "/feature\n/repo/.git\nfeature\n"
			case len(req.Params.Argv) > 2 && req.Params.Argv[2] == "rev-list":
				stdout = "2\t3\n"
			default:
				return
			}
			reply, _ := json.Marshal(map[string]any{"result": map[string]any{"code": 0, "stdout": []byte(stdout)}})
			w.Send(0, protocol.Data, reply)
		case "terminal.run":
			space, tab := req.Params.Labels["herdr.space"], req.Params.Labels["herdr.tab"]
			if !req.Params.Keep || space == "" || tab == "" || req.Params.Labels["myherdr.space"] != space {
				return
			}
			address := "t2"
			if req.Params.On != "" {
				address = req.Params.On + "/t2"
			}
			if os.Getenv("MYHERDR_FAKE_SPLIT") == "1" {
				if req.Params.On != "dev" || space != "s1" || tab != "tab" {
					return
				}
				switch req.Params.Cwd {
				case "/project":
				case "/child":
					address = "dev/t3"
				default:
					return
				}
			}
			reply, _ := json.Marshal(map[string]any{"result": map[string]any{"address": address, "name": "new", "cwd": req.Params.Cwd, "keep": true, "labels": req.Params.Labels}})
			w.Send(0, protocol.Data, reply)
		case "terminal.attach":
			if req.Params.Cols <= 0 || req.Params.Rows <= 0 {
				return
			}
			if line := os.Getenv("MYHERDR_FAKE_LINE"); line != "" {
				if req.Params.SizeControl != (mode != "") {
					return
				}
				fakeReplay(w, req.Params.Cols, req.Params.Rows, line, mode == "ordered")
				return
			}
			w.Send(0, protocol.Data, []byte(`{"result":{"channel":9}}`))
			if req.Params.Terminal == "theme" {
				w.Send(9, protocol.Data, []byte(req.Params.Display.Bg+" "+req.Params.Display.Fg+"\r\n"))
			}
			w.Send(9, protocol.Data, []byte("connected to "+req.Params.Terminal+"\r\n$ "))
			for {
				ch, kind, p, err := w.Receive()
				if err != nil || kind == protocol.Close {
					return
				}
				if kind == protocol.Data && string(p) == "drop" {
					w.Send(ch, protocol.Close, []byte(`{}`))
					return
				}
				if kind == protocol.Data {
					w.Send(ch, kind, p)
				}
			}
		}
	}
}
