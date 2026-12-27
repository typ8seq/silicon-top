package ui

import (
	"fmt"
	"net"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/typ8seq/silicon-top/internal/mactop"
	"github.com/typ8seq/silicon-top/internal/model"
	"github.com/typ8seq/silicon-top/internal/ui/widgets"
)

// ---------------------------------------------------------------------------
// Temps

func (a *App) tempStyle(g mactop.TempGroup) lipgloss.Style {
	th := a.cfg.Theme
	if g.Group == mactop.AmbientGroup {
		return th.Dim
	}
	return th.TempStyle(g.MaxCelsius, a.cfg.Thresholds.TempWarn, a.cfg.Thresholds.TempCrit)
}

func (a *App) tempsLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	if !h.Caps.Temps {
		if h.Caps.SoC && s.Soc.CPUTemp > 0 {
			return []string{"cpu " + widgets.Celsius(float64(s.Soc.CPUTemp)) + "  gpu " + widgets.Celsius(float64(s.Soc.GPUTemp))}
		}
		return a.na()
	}
	groups := s.SortedTemperatures()
	cols := max(1, min(3, w/17))
	rows := (len(groups) + cols - 1) / cols
	colW := w / cols
	var lines []string
	for r := range rows {
		var b strings.Builder
		for c := range cols {
			idx := c*rows + r
			if idx >= len(groups) {
				break
			}
			g := groups[idx]
			st := a.tempStyle(g)
			name := widgets.Fit(shortGroup(g.Group), colW-10)
			cell := st.Render(name) + " " + st.Render(widgets.Right(fmt.Sprintf("%.0f°", g.AvgCelsius), 4)) + th.Dim.Render(widgets.Right(fmt.Sprintf("%.0f", g.MaxCelsius), 4))
			b.WriteString(widgets.Fit(cell, colW))
		}
		lines = append(lines, b.String())
	}
	if len(lines) > hgt && hgt > 0 {
		lines = lines[:hgt]
		lines[hgt-1] = widgets.Fit(lines[hgt-1], w-10) + th.Dim.Render(" t: more")
	}
	return lines
}

func shortGroup(g string) string {
	switch g {
	case "CPU E-Core":
		return "E-Core"
	case "CPU P-Core":
		return "P-Core"
	case "CPU S-Core":
		return "S-Core"
	case "SoC Package":
		return "SoC"
	default:
		return g
	}
}

func (a *App) tempsExpandedLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	if !h.Caps.Temps {
		return a.na()
	}
	hdr := fmt.Sprintf("%-14s %6s %6s %6s %7s  history (max)", "group", "avg", "min", "max", "sensors")
	lines := []string{th.Dim.Render(hdr)}
	sparkW := w - len(hdr) + len("history (max)")
	for _, g := range s.SortedTemperatures() {
		st := a.tempStyle(g)
		row := fmt.Sprintf("%-14s %6.1f %6.1f %6.1f %7d  ", widgets.Fit(g.Group, 14), g.AvgCelsius, g.MinCelsius, g.MaxCelsius, g.SensorCount)
		key := "tempgroup." + strings.ReplaceAll(g.Group, " ", "_") + ".max"
		switch {
		case g.Group == mactop.AmbientGroup:
			row = th.Dim.Render(row + "(room temperature · excluded from alerts)")
		case sparkW >= 8:
			row = st.Render(row) + widgets.SparkRange(h.Series.Get(key).Values(sparkW), sparkW, st)
		default:
			row = st.Render(row)
		}
		lines = append(lines, row)
	}
	lines = append(lines, "", th.Dim.Render(fmt.Sprintf("warn ≥ %.0f°C · crit ≥ %.0f°C · t to close", a.cfg.Thresholds.TempWarn, a.cfg.Thresholds.TempCrit)))
	return lines
}

// ---------------------------------------------------------------------------
// Fans

func (a *App) fansLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	if !h.Caps.Fans {
		if h.Caps.SoC {
			return []string{th.Dim.Render("fanless")}
		}
		return a.na()
	}
	var lines []string
	perFan := max(1, hgt/len(s.Fans))
	for _, f := range s.Fans {
		rpm := fmt.Sprintf("%d", f.RPM)
		if !f.TachReadable {
			rpm = "—"
		}
		head := th.Fan.Bold(true).Render(f.Name) + " " + rpm + th.Dim.Render(" rpm → "+fmt.Sprint(f.TargetRPM)) + th.Dim.Render(" "+f.Mode)
		if f.MaxRPM > 0 && f.RPM >= f.MaxRPM {
			head += " " + th.Warn.Render("MAX")
		}
		lines = append(lines, widgets.Fit(head, w))
		if perFan >= 2 && f.MaxRPM > f.MinRPM {
			frac := float64(f.RPM-f.MinRPM) / float64(f.MaxRPM-f.MinRPM)
			label := th.Dim.Render(fmt.Sprintf("%d", f.MinRPM))
			tail := th.Dim.Render(fmt.Sprintf("%d", f.MaxRPM))
			barW := w - lipgloss.Width(label) - lipgloss.Width(tail) - 2
			lines = append(lines, label+" "+widgets.Bar(frac, barW, th.Fan, th.Empty)+" "+tail)
		}
		if perFan >= 3 {
			key := fmt.Sprintf("fan.%d.rpm", f.ID)
			lines = append(lines, widgets.SparkRange(h.Series.Get(key).Values(w), w, th.Fan))
		}
	}
	return lines
}

// ---------------------------------------------------------------------------
// Net / Disk

func (a *App) netLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	nd := s.NetDisk
	net := th.NetIn.Render("↓ "+widgets.BytesRate(nd.InBytesPerSec)) + "  " + th.NetOut.Render("↑ "+widgets.BytesRate(nd.OutBytesPerSec))
	disk := th.Disk.Render("disk r "+widgets.KBRate(nd.ReadKBytesPerSec)) + "  " + th.Disk.Render("w "+widgets.KBRate(nd.WriteKBytesPerSec))
	lines := []string{}
	labelW := max(lipgloss.Width(net), lipgloss.Width(disk)) + 1
	sparkW := w - labelW
	if sparkW >= 8 && hgt >= 2 {
		_, peakIn, _ := h.Series.Get("net.in").Stats()
		_, peakOut, _ := h.Series.Get("net.out").Stats()
		lines = append(lines, widgets.Fit(net, labelW)+widgets.Spark(h.Series.Get("net.in").Values(sparkW), sparkW, 0, max(peakIn, peakOut), th.NetIn))
		lines = append(lines, widgets.Fit(disk, labelW)+widgets.Spark(h.Series.Get("disk.read_kb").Values(sparkW), sparkW, 0, 0, th.Disk))
	} else {
		lines = append(lines, net, disk)
	}
	if hgt >= 3 {
		extra := th.Dim.Render(fmt.Sprintf("pkts ↓%.0f/s ↑%.0f/s · ops r %.0f w %.0f", nd.InPacketsPerSec, nd.OutPacketsPerSec, nd.ReadOpsPerSec, nd.WriteOpsPerSec))
		if s.TBNetBytesInSec > 0 || s.TBNetBytesOutSec > 0 {
			extra = "TB net ↓ " + widgets.BytesRate(s.TBNetBytesInSec) + " ↑ " + widgets.BytesRate(s.TBNetBytesOutSec)
		}
		lines = append(lines, extra)
	}
	if hgt >= 4 {
		sparkW := w
		lines = append(lines, widgets.Spark(h.Series.Get("net.out").Values(sparkW), sparkW, 0, 0, th.NetOut))
	}
	return lines
}

// ---------------------------------------------------------------------------
// Wi-Fi

func (a *App) wifiLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	nl := s.NetworkLinks
	var lines []string
	name := ""
	if wf := nl.WiFi; wf != nil {
		name = wf.Interface
		state := th.Good.Render("connected")
		if !wf.Connected {
			state = th.Dim.Render("disconnected")
		}
		l := th.Accent.Bold(true).Render(wf.Interface) + " " + wf.PHYMode
		if wf.Generation != "" {
			l += th.Dim.Render(" (" + wf.Generation + ")")
		}
		lines = append(lines, l+fmt.Sprintf(" · tx %d Mb/s · ", wf.TxRateMbps)+state)
	}
	// Without a Wi-Fi address, describe whatever carries the default route.
	it := h.Net.Interface(name)
	if it == nil && h.Net != nil {
		if it = h.Net.Interface(h.Net.Default); it != nil && name != it.Name {
			lines = append(lines, th.Accent.Bold(true).Render(it.Name)+" wired")
		}
	}
	if len(lines) == 0 {
		lines = append(lines, th.Dim.Render("no Wi-Fi interface reported"))
	}
	if it != nil {
		lines = append(lines, a.netField("IP", cidr(it))+"  "+a.netField("gateway", it.Gateway))
		dhcp, dns := a.netField("DHCP", dhcpText(it)), th.Dim.Render("DNS ")
		if room := hgt - len(lines); room >= 2 {
			lines = append(lines, dhcp, dns+fitList(it.DNS, w-4))
		} else {
			lines = append(lines, dhcp+"  "+dns+fitList(it.DNS, w-lipgloss.Width(dhcp)-6))
		}
	}
	var up []string
	down := 0
	for _, e := range nl.Ethernet {
		if e.LinkUp {
			up = append(up, e.Name+" "+e.SpeedFormatted)
		} else {
			down++
		}
	}
	if len(up) > 0 {
		lines = append(lines, "eth "+strings.Join(up, ", "))
	}
	if down > 0 && hgt >= len(lines)+1 {
		lines = append(lines, th.Dim.Render(fmt.Sprintf("%d ethernet links down", down)))
	}
	return lines
}

func (a *App) netField(label, v string) string {
	if v == "" {
		v = "—"
	}
	return a.cfg.Theme.Dim.Render(label+" ") + v
}

// cidr renders the address with its prefix length when the mask is known.
func cidr(it *mactop.NetIf) string {
	if m := net.ParseIP(it.Mask).To4(); m != nil {
		if ones, bits := net.IPMask(m).Size(); bits == 32 {
			return fmt.Sprintf("%s/%d", it.IP, ones)
		}
	}
	return it.IP
}

func dhcpText(it *mactop.NetIf) string {
	if it.DHCP == "" {
		return "not used"
	}
	return it.DHCP
}

// fitList joins as many items as fit in w cells and counts the rest.
func fitList(items []string, w int) string {
	if len(items) == 0 {
		return "—"
	}
	for n := len(items); n > 1; n-- {
		s := strings.Join(items[:n], ", ")
		if n < len(items) {
			s += fmt.Sprintf(" +%d", len(items)-n)
		}
		if lipgloss.Width(s) <= w {
			return s
		}
	}
	if len(items) > 1 {
		return fmt.Sprintf("%s +%d", items[0], len(items)-1)
	}
	return items[0]
}

// ---------------------------------------------------------------------------
// Processes

type procSort int

const (
	sortCPU procSort = iota
	sortMem
	sortGPU
	sortPID
	sortCount
)

// splitProcsWidth is the terminal width from which the process row is split.
const splitProcsWidth = 120

func (p procSort) String() string {
	return [...]string{"cpu", "memory", "gpu", "pid"}[p]
}

func (a *App) filteredProcs(h *model.Host) []mactop.Process {
	q := strings.ToLower(strings.TrimSpace(a.filter.Value()))
	procs := make([]mactop.Process, 0, len(h.Procs))
	for _, p := range h.Procs {
		if q == "" || strings.Contains(strings.ToLower(p.Command), q) || strings.Contains(fmt.Sprint(p.PID), q) {
			procs = append(procs, p)
		}
	}
	sortProcs(procs, a.procSort)
	return procs
}

func sortProcs(procs []mactop.Process, by procSort) {
	sort.SliceStable(procs, func(i, j int) bool {
		x, y := procs[i], procs[j]
		switch by {
		case sortGPU:
			return x.GPUMsPerS > y.GPUMsPerS
		case sortMem:
			return x.RSSKB > y.RSSKB
		case sortPID:
			return x.PID < y.PID
		default:
			if x.CPUPercent == y.CPUPercent {
				return x.RSSKB > y.RSSKB
			}
			return x.CPUPercent > y.CPUPercent
		}
	})
}

// topMemLines is the compact list of the biggest memory users.
func (a *App) topMemLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	if h.Latest == nil {
		return a.waiting(h)
	}
	if len(h.Procs) == 0 {
		return a.na()
	}
	procs := append([]mactop.Process(nil), h.Procs...)
	sortProcs(procs, sortMem)
	lines := []string{th.Dim.Render(widgets.Right("PID", 7)) + th.Accent.Bold(true).Render(widgets.Right("RSS", 10)+widgets.Right("MEM%", 7)) + "  " + th.Dim.Render("COMMAND")}
	for i := 0; i < len(procs) && i < hgt-1; i++ {
		p := procs[i]
		lines = append(lines, widgets.Right(fmt.Sprint(p.PID), 7)+
			th.Mem.Render(widgets.Right(widgets.Bytes(float64(p.RSSKB)*1024), 10))+
			widgets.Right(fmt.Sprintf("%.1f", p.MemPercent), 7)+
			"  "+widgets.Fit(p.Command, max(w-26, 4)))
	}
	return lines
}

func (a *App) procsLines(h *model.Host, w, hgt int, focused bool) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	if len(h.Procs) == 0 {
		return a.na()
	}
	procs := a.filteredProcs(h)
	col := func(name string, ps procSort, width int) string {
		cell := widgets.Right(name, width)
		if ps == a.procSort {
			return th.Accent.Bold(true).Render(cell)
		}
		return th.Dim.Render(cell)
	}
	hdr := col("PID", sortPID, 7) + col("CPU%", sortCPU, 7) + col("GPU ms/s", sortGPU, 9) + col("MEM%", sortMem, 7) + col("RSS", sortMem, 10) + "  " + th.Dim.Render("COMMAND")
	lines := []string{hdr}
	rows := hgt - 1
	a.procRows = rows
	if rows <= 0 {
		return lines
	}
	if a.procSel >= len(procs) {
		a.procSel = max(len(procs)-1, 0)
	}
	if a.procSel < a.procOffset {
		a.procOffset = a.procSel
	}
	if a.procSel >= a.procOffset+rows {
		a.procOffset = a.procSel - rows + 1
	}
	// Stay on a full page when the list shrinks or the window grows.
	a.procOffset = min(a.procOffset, max(len(procs)-rows, 0))
	cmdW := w - 40 - 2
	for i := a.procOffset; i < len(procs) && i < a.procOffset+rows; i++ {
		p := procs[i]
		gpu := "      ·  "
		if p.GPUMsPerS > 0 {
			gpu = widgets.Right(fmt.Sprintf("%.1f", p.GPUMsPerS), 9)
		}
		row := widgets.Right(fmt.Sprint(p.PID), 7) +
			th.LoadStyle(p.CPUPercent).Render(widgets.Right(fmt.Sprintf("%.1f", p.CPUPercent), 7)) +
			th.GPU.Render(gpu) +
			widgets.Right(fmt.Sprintf("%.1f", p.MemPercent), 7) +
			widgets.Right(widgets.Bytes(float64(p.RSSKB)*1024), 10) +
			"  " + widgets.Fit(p.Command, max(cmdW, 4))
		if focused && i == a.procSel {
			row = th.Select.Render(widgets.Fit(row, w))
		}
		lines = append(lines, row)
	}
	if len(procs) == 0 {
		lines = append(lines, th.Dim.Render("no processes match "+a.filter.Value()))
	}
	return lines
}

// ---------------------------------------------------------------------------
// Info overlay: parsed-but-unlisted data

func (a *App) infoLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	var lines []string
	sec := func(t string) { lines = append(lines, th.Title.Render(t)) }

	if h.Net != nil {
		sec("Network")
		for i := range h.Net.Interfaces {
			it := &h.Net.Interfaces[i]
			l := "  " + widgets.Fit(it.Name, 5) + a.netField("IP", cidr(it)) + "  " + a.netField("gateway", it.Gateway) + "  " + a.netField("DHCP", dhcpText(it))
			if it.Name == h.Net.Default {
				l += th.Good.Render("  default route")
			}
			lines = append(lines, l, "       "+a.netField("DNS", strings.Join(it.DNS, ", ")))
		}
		lines = append(lines, "")
	}
	sec("Volumes")
	if len(s.Volumes) == 0 {
		lines = append(lines, th.Dim.Render("  none reported"))
	}
	for _, v := range s.Volumes {
		barW := min(30, w-40)
		lines = append(lines, fmt.Sprintf("  %-18s %6.1f/%6.1f GB %s %s", widgets.Fit(v.Name, 18), v.UsedGB, v.TotalGB, widgets.Bar(v.UsedPercent/100, barW, th.Disk, th.Empty), th.LoadStyle(v.UsedPercent).Render(fmt.Sprintf("%.0f%%", v.UsedPercent))))
	}

	lines = append(lines, "")
	sec("Listening ports")
	if ps := s.PortsSummary; ps != nil {
		lines = append(lines, th.Dim.Render(fmt.Sprintf("  %d total · %d external · %d tcp · %d udp", ps.Total, ps.External, ps.TCP, ps.UDP)))
	}
	shown := 0
	for _, p := range s.Ports {
		if !p.External {
			continue
		}
		if shown >= 12 {
			lines = append(lines, th.Dim.Render(fmt.Sprintf("  … %d more", len(s.Ports)-shown)))
			break
		}
		lines = append(lines, fmt.Sprintf("  %5d/%-3s %-16s %-24s %s", p.Port, strings.ToLower(p.Protocol), widgets.Fit(p.Bind, 16), widgets.Fit(p.Command, 24), th.Dim.Render(fmt.Sprintf("pid %d est %d", p.PID, p.Established))))
		shown++
	}

	lines = append(lines, "")
	sec("Thunderbolt")
	if s.Thunderbolt == nil || len(s.Thunderbolt.Buses) == 0 {
		lines = append(lines, th.Dim.Render("  none reported"))
	} else {
		for _, b := range s.Thunderbolt.Buses {
			st := th.Dim
			if strings.HasPrefix(b.Status, "Active") {
				st = th.Good
			}
			l := fmt.Sprintf("  %s %-16s %s %s", b.Icon, b.Name, st.Render(widgets.Fit(b.Status, 14)), th.Dim.Render(b.Speed))
			for _, d := range b.Devices {
				l += "  " + d.Name + th.Dim.Render(" ("+d.InfoString+")")
			}
			lines = append(lines, l)
		}
	}

	lines = append(lines, "")
	sec("RDMA")
	rd := th.Dim
	if s.RDMA.Available {
		rd = th.Good
	}
	lines = append(lines, "  "+rd.Render(s.RDMA.Status))
	for _, d := range s.RDMA.Devices {
		lines = append(lines, fmt.Sprintf("  %s %s %s mtu %d %s", d.Name, d.Transport, d.PortState, d.ActiveMTU, d.Interface))
	}

	if h.Caps.SoC {
		lines = append(lines, "")
		sec("Neural Engine")
		ane := fmt.Sprintf("  power %s · bw %s", widgets.Watts(s.Soc.ANEPower), widgets.GBs(s.Soc.ANEBWCombined))
		switch {
		case s.Soc.ANEExclave || s.Soc.ANEPowered:
			if s.Soc.ANEActive > 0 {
				ane += " · powered"
			} else {
				ane += " · idle"
			}
		default:
			ane += fmt.Sprintf(" · active %.0f%%", s.Soc.ANEActive)
		}
		if s.Soc.ANEClusterCount > 0 {
			ane += fmt.Sprintf(" · %d cluster(s)", s.Soc.ANEClusterCount)
		}
		lines = append(lines, ane)
	}

	lines = append(lines, "", th.Dim.Render("i or esc to close"))
	return lines
}

// ---------------------------------------------------------------------------
// Help overlay

func (a *App) helpLines(w, hgt int) []string {
	th := a.cfg.Theme
	lines := []string{th.Title.Render("silicon-top keys"), ""}
	for _, col := range a.keys.FullHelp() {
		for _, b := range col {
			lines = append(lines, "  "+th.Key.Render(widgets.Fit(b.Help().Key, 10))+" "+b.Help().Desc)
		}
		lines = append(lines, "")
	}
	lines = append(lines,
		th.Title.Render("Data source"), "",
		"  silicon-top renders mactop's headless NDJSON stream:",
		th.Dim.Render("  mactop --headless --format json --interval <ms>"),
		"",
		"  For Prometheus metrics use mactop's own endpoint on :9101,",
		"  started by `brew services start mactop`.",
		"",
		th.Dim.Render("? or esc to close"),
	)
	return lines
}
