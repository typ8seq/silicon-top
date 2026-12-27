package ui

import (
	"fmt"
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
	if wf := nl.WiFi; wf != nil {
		state := th.Good.Render("connected")
		if !wf.Connected {
			state = th.Dim.Render("disconnected")
		}
		l := th.Accent.Bold(true).Render(wf.Interface) + " " + wf.PHYMode
		if wf.Generation != "" {
			l += th.Dim.Render(" (" + wf.Generation + ")")
		}
		lines = append(lines, l)
		lines = append(lines, fmt.Sprintf("tx %d Mb/s · ", wf.TxRateMbps)+state)
	} else {
		lines = append(lines, th.Dim.Render("no Wi-Fi interface reported"))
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

// ---------------------------------------------------------------------------
// Processes

type procSort int

const (
	sortCPU procSort = iota
	sortGPU
	sortMem
	sortRSS
	sortPID
	sortCount
)

func (p procSort) String() string {
	return [...]string{"cpu", "gpu", "mem", "rss", "pid"}[p]
}

func (a *App) filteredProcs(s *mactop.Sample) []mactop.Process {
	q := strings.ToLower(strings.TrimSpace(a.filter.Value()))
	procs := make([]mactop.Process, 0, len(s.Processes))
	for _, p := range s.Processes {
		if q == "" || strings.Contains(strings.ToLower(p.Command), q) || strings.Contains(fmt.Sprint(p.PID), q) {
			procs = append(procs, p)
		}
	}
	sort.SliceStable(procs, func(i, j int) bool {
		x, y := procs[i], procs[j]
		switch a.procSort {
		case sortGPU:
			return x.GPUMsPerS > y.GPUMsPerS
		case sortMem:
			return x.MemPercent > y.MemPercent
		case sortRSS:
			return x.RSSKB > y.RSSKB
		case sortPID:
			return x.PID < y.PID
		default:
			return x.CPUPercent > y.CPUPercent
		}
	})
	return procs
}

func (a *App) procsLines(h *model.Host, w, hgt int, focused bool) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	if !h.Caps.Processes {
		return a.na()
	}
	procs := a.filteredProcs(s)
	col := func(name string, ps procSort, width int) string {
		cell := widgets.Right(name, width)
		if ps == a.procSort {
			return th.Accent.Bold(true).Render(cell)
		}
		return th.Dim.Render(cell)
	}
	hdr := col("PID", sortPID, 7) + col("CPU%", sortCPU, 7) + col("GPU ms/s", sortGPU, 9) + col("MEM%", sortMem, 7) + col("RSS", sortRSS, 10) + "  " + th.Dim.Render("COMMAND")
	lines := []string{hdr}
	rows := hgt - 1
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
