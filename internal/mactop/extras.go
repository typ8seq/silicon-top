package mactop

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
)

// Extra is data silicon-top collects itself because mactop's stream does not
// have it: the full process list and per-interface network settings.
type Extra struct {
	Processes []Process `json:"processes,omitempty"`
	Net       *NetInfo  `json:"net,omitempty"` // nil = unchanged since the last Extra
}

// NetInfo describes the host's IPv4 configuration.
type NetInfo struct {
	Default    string  `json:"default"` // interface of the default route
	Interfaces []NetIf `json:"interfaces"`
}

// NetIf is one en* interface with an IPv4 address.
type NetIf struct {
	Name    string   `json:"name"`
	IP      string   `json:"ip"`
	Mask    string   `json:"mask,omitempty"`
	Gateway string   `json:"gateway,omitempty"`
	DHCP    string   `json:"dhcp,omitempty"` // server address; "" when configured by hand
	DNS     []string `json:"dns,omitempty"`
}

// Interface returns the named interface, or nil.
func (n *NetInfo) Interface(name string) *NetIf {
	if n == nil {
		return nil
	}
	for i := range n.Interfaces {
		if n.Interfaces[i].Name == name {
			return &n.Interfaces[i]
		}
	}
	return nil
}

// ParseExtras reads the line protocol of internal/probe/extras.sh and calls
// emit once per complete frame. Lines it does not understand are skipped.
func ParseExtras(r io.Reader, emit func(*Extra)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	ex, net := &Extra{}, &NetInfo{}
	for sc.Scan() {
		kind, rest, _ := strings.Cut(sc.Text(), " ")
		switch kind {
		case "P":
			if p, ok := parsePS(rest); ok {
				ex.Processes = append(ex.Processes, p)
			}
		case "D":
			net.Default = strings.TrimSpace(rest)
		case "N":
			f := strings.Fields(rest)
			if len(f) != 3 {
				continue // the setting is not present on this interface
			}
			it := net.Interface(f[0])
			if it == nil {
				net.Interfaces = append(net.Interfaces, NetIf{Name: f[0]})
				it = &net.Interfaces[len(net.Interfaces)-1]
			}
			switch f[1] {
			case "ip":
				it.IP = f[2]
			case "mask":
				it.Mask = f[2]
			case "gateway":
				it.Gateway = f[2]
			case "dhcp":
				it.DHCP = f[2]
			case "dns":
				it.DNS = append(it.DNS, f[2])
			}
		case "E":
			if strings.TrimSpace(rest) == "1" {
				ex.Net = net
			}
			emit(ex)
			ex, net = &Extra{}, &NetInfo{}
		}
	}
	return sc.Err()
}

// parsePS parses "pid cpu mem rss command", where command is a full path that
// may contain spaces.
func parsePS(s string) (Process, bool) {
	var f [4]string
	for i := range f {
		s = strings.TrimLeft(s, " ")
		var ok bool
		if f[i], s, ok = strings.Cut(s, " "); !ok {
			return Process{}, false
		}
	}
	num := func(v string) float64 {
		n, _ := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64)
		return n
	}
	pid, err := strconv.Atoi(f[0])
	cmd := strings.TrimSpace(s)
	if err != nil || cmd == "" {
		return Process{}, false
	}
	if strings.HasPrefix(cmd, "/") {
		cmd = path.Base(cmd)
	}
	var p Process
	p.PID, p.Command = pid, cmd
	p.CPUPercent, p.MemPercent = num(f[1]), num(f[2])
	p.RSSKB = int64(num(f[3]))
	return p, true
}

// MergeProcesses overlays mactop's live CPU and GPU figures on the full list.
// GPU time is known only for the processes mactop reports.
func MergeProcesses(all, live []Process) []Process {
	if len(all) == 0 {
		return live
	}
	out := make([]Process, len(all), len(all)+len(live))
	copy(out, all)
	at := make(map[int]int, len(all))
	for i, p := range out {
		at[p.PID] = i
	}
	for _, p := range live {
		if i, ok := at[p.PID]; ok {
			out[i].CPUPercent, out[i].GPUMsPerS = p.CPUPercent, p.GPUMsPerS
		} else {
			out = append(out, p)
		}
	}
	return out
}

func (o Options) extrasPause() string {
	return strconv.Itoa(max(2, int(o.Interval/time.Second)))
}

// runExtras keeps the extras script running until ctx ends. Failures are
// silent: the main stream reports connection trouble, and without extras the
// UI falls back to what mactop sends.
func runExtras(ctx context.Context, host string, command func(ctx context.Context) *exec.Cmd, out chan<- Event) {
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		cmd := command(ctx)
		cmd.WaitDelay = time.Second
		if stdout, err := cmd.StdoutPipe(); err == nil && cmd.Start() == nil {
			_ = ParseExtras(stdout, func(ex *Extra) {
				backoff = 2 * time.Second
				send(ctx, out, Event{Host: host, Extra: ex})
			})
			_ = cmd.Wait()
		}
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return
		}
		backoff = min(backoff*2, 60*time.Second)
	}
}
