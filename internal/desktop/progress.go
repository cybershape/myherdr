package desktop

import (
	"strconv"
	"strings"

	"myherdr/internal/core"
)

type progressConn struct {
	*core.Stream
	scan       progressScanner
	onReady    func()
	onProgress func(string)
}

func (c *progressConn) Read(buf []byte) (int, error) {
	n, err := c.Stream.Read(buf)
	if n > 0 && c.onReady != nil {
		c.onReady()
		c.onReady = nil
	}
	c.scan.feed(buf[:n], c.onProgress)
	return n, err
}

type progressScanner struct {
	escape, osc bool
	buf         [16]byte
	n           int
}

func (p *progressScanner) feed(b []byte, emit func(string)) {
	for _, c := range b {
		if p.escape {
			p.escape = false
			if p.osc && c == '\\' {
				p.finish(emit)
				continue
			}
			p.osc, p.n = c == ']', 0
			if c == ']' {
				continue
			}
		}
		switch c {
		case 0x1b:
			p.escape = true
		case 0x18, 0x1a:
			p.osc = false
		case 7:
			if p.osc {
				p.finish(emit)
			}
		default:
			if p.osc {
				if p.n == len(p.buf) || p.n < 4 && c != "9;4;"[p.n] {
					p.osc = false
					continue
				}
				p.buf[p.n] = c
				p.n++
			}
		}
	}
}

func (p *progressScanner) finish(emit func(string)) {
	p.osc = false
	if p.n < 5 {
		return
	}
	state, raw, _ := strings.Cut(string(p.buf[4:p.n]), ";")
	percent := ""
	if raw != "" {
		n, err := strconv.ParseUint(raw, 10, 8)
		if err != nil || n > 100 {
			return
		}
		percent = strconv.Itoa(int(n)) + "%"
	}
	switch state {
	case "0":
		emit("")
	case "1":
		if percent != "" {
			emit(percent)
		}
	case "2":
		emit(strings.TrimSpace("Error " + percent))
	case "3":
		emit("In progress")
	case "4":
		emit(strings.TrimSpace("Paused " + percent))
	}
}
