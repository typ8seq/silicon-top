package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/typ8seq/silicon-top/internal/mactop"
	"github.com/typ8seq/silicon-top/internal/model"
	"github.com/typ8seq/silicon-top/internal/ui/widgets"
)

const notAvailable = "not available on this host"

// box draws a bordered panel of exactly r.W×r.H cells with title in the top
// border. lines are the inner content (padded/truncated to fit).
func (a *App) box(title string, badge string, lines []string, r Rect, focused bool) string {
	th := a.cfg.Theme
	if r.W < 4 || r.H < 2 {
		return ""
	}
	bs := th.Border
	if focused {
		bs = th.Focus
	}
	innerW := r.W - 4
	innerH := r.H - 2

	t := " " + th.Title.Render(title) + " "
	if badge != "" {
		t += badge + " "
	}
	tw := lipgloss.Width(t)
	if tw > r.W-2 {
		t = widgets.Fit(t, r.W-2)
		tw = r.W - 2
	}
	top := bs.Render("╭─") + t + bs.Render(strings.Repeat("─", max(r.W-3-tw, 0))+"╮")
	bottom := bs.Render("╰" + strings.Repeat("─", r.W-2) + "╯")

	content := widgets.Lines(strings.Join(lines, "\n"), innerW, innerH)
	var b strings.Builder
	b.WriteString(top)
	for _, l := range content {
		b.WriteByte('\n')
		b.WriteString(bs.Render("│") + " " + l + " " + bs.Render("│"))
	}
	b.WriteByte('\n')
	b.WriteString(bottom)
	return b.String()
}

func (a *App) na() []string {
	return []string{a.cfg.Theme.Dim.Render(notAvailable)}
}

func (a *App) waiting(h *model.Host) []string {
	th := a.cfg.Theme
	if h.LastErr != nil {
		return []string{th.Warn.Render("error: ") + th.Text.Render(h.LastErr.Error()), th.Dim.Render(h.Status)}
	}
	return []string{th.Dim.Render("waiting for first sample… (" + h.Status + ")")}
}

// ---------------------------------------------------------------------------
// Header / footer

// headerPart is one header segment with a drop priority: when the line is
// too long, higher numbers are dropped first.
type headerPart struct {
	text string
	prio int
}

func (a *App) header(w int) string {
	th := a.cfg.Theme
	h := a.host()
	parts := []headerPart{{th.Accent.Bold(true).Render("silicon-top"), 0}}
	add := func(prio int, text string) { parts = append(parts, headerPart{text, prio}) }

	hostLabel := h.Name
	if len(a.order) > 1 {
		hostLabel = fmt.Sprintf("%s (%d/%d)", h.Name, a.active+1, len(a.order))
	}
	add(0, hostLabel)

	if s := h.Latest; s != nil {
		si := s.SystemInfo
		chip := shortChip(si.Name)
		var cores []string
		if si.ECoreCount > 0 {
			cores = append(cores, fmt.Sprintf("%dE", si.ECoreCount))
		}
		if si.PCoreCount > 0 {
			cores = append(cores, fmt.Sprintf("%dP", si.PCoreCount))
		}
		if si.SCoreCount > 0 {
			cores = append(cores, fmt.Sprintf("%dS", si.SCoreCount))
		}
		if len(cores) > 0 {
			chip += " " + strings.Join(cores, "/")
		}
		if si.GPUCoreCount > 0 {
			chip += fmt.Sprintf(" · %d GPU", si.GPUCoreCount)
		}
		add(3, chip)

		ts := "thermal " + s.ThermalState
		if !model.ThermalNominal[s.ThermalState] {
			ts = th.ForLevel(s.ThermalState == "Critical", true).Render(ts)
		}
		add(2, ts)
		add(2, powerSource(s))
	}
	if h.Intel || h.Caps.Intel {
		add(1, th.Warn.Render("intel · degraded"))
	}
	if h.Version != "" {
		add(5, "mactop "+h.Version)
	}
	add(6, h.Interval.String())
	if cs := h.Series.Get("cpu.usage"); cs.Len() > 0 {
		add(4, fmt.Sprintf("%d/%d", cs.Len(), cs.Cap()))
	}
	if h.BadLines > 0 {
		add(1, th.Warn.Render(fmt.Sprintf("%d bad lines", h.BadLines)))
	}

	alerts := h.Evaluate(a.cfg.Thresholds, a.now)
	var right string
	if len(alerts) > 0 {
		var tags []string
		for i, al := range alerts {
			if i >= 3 {
				tags = append(tags, th.Dim.Render(fmt.Sprintf("+%d", len(alerts)-3)))
				break
			}
			tags = append(tags, th.ForLevel(al.Level == model.LevelCrit, true).Render("⚠ "+al.Text))
		}
		right = strings.Join(tags, " ") + " "
	} else if h.Latest != nil && h.Status == "live" {
		right = th.Good.Render("● live") + " "
	} else {
		right = th.Dim.Render(h.Status) + " "
	}

	sep := th.Dim.Render(" │ ")
	join := func() string {
		texts := make([]string, len(parts))
		for i, p := range parts {
			texts[i] = p.text
		}
		return " " + strings.Join(texts, sep) + " "
	}
	left := join()
	// Drop the least important segments until the line fits.
	for lipgloss.Width(left)+lipgloss.Width(right) > w && len(parts) > 2 {
		worst, idx := -1, -1
		for i, p := range parts {
			if p.prio > worst {
				worst, idx = p.prio, i
			}
		}
		if worst <= 0 {
			break
		}
		parts = append(parts[:idx], parts[idx+1:]...)
		left = join()
	}
	return th.Header.Render(widgets.Join(left, right, w))
}

// shortChip trims marketing noise from CPU brand strings so Intel names fit
// the header ("Intel(R) Core(TM) i7-9750H CPU @ 2.60GHz" → "Core i7-9750H").
func shortChip(name string) string {
	for _, junk := range []string{"(R)", "(TM)", "(tm)", "Intel ", " CPU"} {
		name = strings.ReplaceAll(name, junk, "")
	}
	if i := strings.Index(name, " @ "); i > 0 {
		name = name[:i]
	}
	return strings.Join(strings.Fields(name), " ")
}

func powerSource(s *mactop.Sample) string {
	var parts []string
	if ps := s.PowerSupply; ps != nil {
		src := ps.Source
		if src == "" {
			if ps.OnACPower {
				src = "AC Power"
			} else {
				src = "Battery"
			}
		}
		if ps.AdapterConnected && ps.AdapterWatts > 0 {
			src += fmt.Sprintf(" %dW", ps.AdapterWatts)
		}
		parts = append(parts, src)
	}
	if b := s.Battery; b != nil && b.Present {
		bt := "battery"
		if b.Percent != nil {
			bt = fmt.Sprintf("battery %d%%", *b.Percent)
		}
		if b.Charging {
			bt += " charging"
		} else if b.State != "" {
			bt += " " + strings.ToLower(b.State)
		}
		parts = append(parts, bt)
	}
	if len(parts) == 0 {
		return "power n/a"
	}
	return strings.Join(parts, " · ")
}

func (a *App) footer(w int) string {
	th := a.cfg.Theme
	if a.filtering {
		return widgets.Fit(" "+th.Key.Render("filter")+" "+a.filter.View()+th.Dim.Render("  enter apply · esc clear"), w)
	}
	var b strings.Builder
	b.WriteString(" ")
	for i, k := range a.keys.ShortHelp() {
		if i > 0 {
			b.WriteString(th.Dim.Render(" · "))
		}
		b.WriteString(th.Key.Render(k.Help().Key) + " " + th.Footer.Render(k.Help().Desc))
	}
	if a.filter.Value() != "" {
		b.WriteString(th.Dim.Render(" · ") + th.Accent.Render("filter: "+a.filter.Value()))
	}
	b.WriteString(" " + th.Dim.Render("focus: "+a.focus.Title()))
	return widgets.Fit(b.String(), w)
}

// ---------------------------------------------------------------------------
// CPU

func (a *App) cpuLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	var lines []string
	clusters := s.Clusters()
	styleFor := func(name string) lipgloss.Style {
		switch name {
		case "E":
			return th.ECore
		case "S":
			return th.SCore
		default:
			return th.PCore
		}
	}
	if h.Caps.Clusters {
		for _, cl := range clusters {
			label := styleFor(cl.Name).Bold(true).Render(fmt.Sprintf("%s %2dc", cl.Name, len(cl.Cores)))
			text := fmt.Sprintf("%s %s %s", label, th.LoadStyle(cl.Active).Render(widgets.Pct(cl.Active)), widgets.Right(widgets.MHz(cl.FreqMHz), 8))
			sparkW := w - lipgloss.Width(text) - 1
			if sparkW >= 8 {
				vals := h.Series.Get("cluster." + cl.Name + ".active").Values(sparkW)
				text += " " + widgets.Spark(vals, sparkW, 0, 100, styleFor(cl.Name))
			}
			lines = append(lines, text)
		}
	} else {
		text := th.Text.Bold(true).Render("CPU") + " " + th.LoadStyle(s.CPUUsage).Render(widgets.Pct(s.CPUUsage))
		sparkW := w - lipgloss.Width(text) - 1
		if sparkW >= 8 {
			text += " " + widgets.Spark(h.Series.Get("cpu.usage").Values(sparkW), sparkW, 0, 100, th.PCore)
		}
		lines = append(lines, text)
	}

	// per-core bars in columns
	type core struct {
		label string
		val   float64
		style lipgloss.Style
	}
	var cores []core
	for _, cl := range clusters {
		for i, v := range cl.Cores {
			cores = append(cores, core{fmt.Sprintf("%s%d", cl.Name, i), v, styleFor(cl.Name)})
		}
	}
	if len(cores) == 0 {
		for i, v := range s.CoreUsages {
			cores = append(cores, core{fmt.Sprintf("%d", i), v, th.PCore})
		}
	}
	rowsAvail := hgt - len(lines)
	if rowsAvail <= 0 || len(cores) == 0 {
		return lines
	}
	cols := (len(cores) + rowsAvail - 1) / rowsAvail
	cols = max(cols, 1)
	if w/cols < 14 {
		cols = max(1, w/14)
	}
	rows := (len(cores) + cols - 1) / cols
	colW := w / cols
	for r := range rows {
		var b strings.Builder
		for c := range cols {
			idx := c*rows + r
			if idx >= len(cores) {
				break
			}
			cr := cores[idx]
			label := cr.style.Render(fmt.Sprintf("%-3s", cr.label))
			pct := widgets.Pct(cr.val)
			barW := colW - 3 - 1 - len(pct) - 2
			cell := label + " " + widgets.Bar(cr.val/100, barW, cr.style, th.Empty) + " " + th.Dim.Render(pct)
			b.WriteString(widgets.Fit(cell, colW))
		}
		lines = append(lines, b.String())
	}
	return lines
}

// ---------------------------------------------------------------------------
// GPU

func (a *App) gpuLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	if !h.Caps.GPU {
		return a.na()
	}
	util := s.GPUUsage
	l1 := th.GPU.Bold(true).Render("util") + " " + th.LoadStyle(util).Render(widgets.Pct(util))
	barW := w - lipgloss.Width(l1) - 1
	if barW > 4 {
		l1 += " " + widgets.Bar(util/100, barW, th.GPU, th.Empty)
	}
	lines := []string{l1}
	if hgt >= 3 {
		lines = append(lines, widgets.Spark(h.Series.Get("gpu.active").Values(w), w, 0, 100, th.GPU))
	}
	stats := []string{
		"freq " + widgets.MHz(float64(s.GPUMetrics.FreqMHz)),
		"pwr " + widgets.Watts(s.Soc.GPUPower),
		"temp " + th.TempStyle(float64(s.Soc.GPUTemp), a.cfg.Thresholds.TempWarn, a.cfg.Thresholds.TempCrit).Render(widgets.Celsius(float64(s.Soc.GPUTemp))),
	}
	lines = append(lines, strings.Join(stats, th.Dim.Render("  ")))
	if hgt >= 4 {
		extra := fmt.Sprintf("%d cores", s.SystemInfo.GPUCoreCount)
		if s.TFLOPsFP32 > 0 {
			extra += fmt.Sprintf("  %.1f TF32 · %.1f TF16", s.TFLOPsFP32, s.TFLOPsFP16)
		}
		if s.Soc.ANEClusterCount > 0 || s.Soc.ANEPower > 0 {
			extra += "  ANE " + widgets.Watts(s.Soc.ANEPower)
		}
		lines = append(lines, th.Dim.Render(extra))
	}
	if hgt >= 6 {
		lines = append(lines, th.Dim.Render("freq history"), widgets.SparkRange(h.Series.Get("gpu.freq").Values(w), w, th.Dim))
	}
	return lines
}

// ---------------------------------------------------------------------------
// Power

var powerLayers = []struct{ key, label string }{
	{"power.cpu", "cpu"}, {"power.gpu", "gpu"}, {"power.dram", "dram"},
	{"power.ane", "ane"}, {"power.gpu_sram", "sram"}, {"power.other", "other"},
}

func (a *App) powerLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	if !h.Caps.SoC {
		return a.na()
	}
	soc := s.Soc
	// mactop's total_power is the whole machine; system_power is only what is
	// left after the SoC rails, so it is already shown as "other" below.
	socW := soc.CPUPower + soc.GPUPower + soc.ANEPower + soc.DRAMPower + soc.GPUSRAMPower
	l1 := th.Text.Bold(true).Render("total "+widgets.Watts(soc.TotalPower)) + th.Dim.Render("  soc ") + widgets.Watts(socW)
	var parts []string
	for i, pl := range powerLayers {
		v := h.Series.Get(pl.key).LatestValue()
		parts = append(parts, th.Power[i%len(th.Power)].Render("■")+" "+pl.label+" "+widgets.Watts(v))
	}
	l2 := strings.Join(parts, " ")
	lines := []string{l1, l2}
	chartH := hgt - 2
	if lipgloss.Width(l2) > w && hgt >= 4 {
		// wrap the legend onto two lines on narrow panels
		lines = []string{l1, strings.Join(parts[:3], " "), strings.Join(parts[3:], " ")}
		chartH = hgt - 3
	}
	if chartH >= 1 {
		layers := make([][]float64, len(powerLayers))
		for i, pl := range powerLayers {
			layers[i] = h.Series.Get(pl.key).Values(w)
		}
		lines = append(lines, widgets.Stack(layers, w, chartH, th.Power, th.Empty)...)
	}
	return lines
}

// ---------------------------------------------------------------------------
// DRAM

func (a *App) dramLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	if !h.Caps.SoC {
		return a.na()
	}
	soc := s.Soc
	l1 := th.Mem.Bold(true).Render("rd ") + widgets.GBs(soc.DRAMReadBW) + th.Dim.Render("  ") +
		th.Swap.Bold(true).Render("wr ") + widgets.GBs(soc.DRAMWriteBW) + th.Dim.Render("  total ") + widgets.GBs(soc.DRAMBWCombined)
	lines := []string{l1}
	_, peak, _ := h.Series.Get("dram.combined").Stats()
	if hgt >= 3 {
		lines = append(lines, widgets.Spark(h.Series.Get("dram.read").Values(w), w, 0, peak, th.Mem))
		lines = append(lines, widgets.Spark(h.Series.Get("dram.write").Values(w), w, 0, peak, th.Swap))
	} else if hgt == 2 {
		lines = append(lines, widgets.Spark(h.Series.Get("dram.combined").Values(w), w, 0, peak, th.Mem))
	}
	if hgt >= 4 {
		lines = append(lines, th.Dim.Render(fmt.Sprintf("peak %s over %s", widgets.GBs(peak), h.Window().Round(1e9))))
	}
	if hgt >= 5 && soc.ANEBWCombined > 0 {
		lines = append(lines, th.Dim.Render("ane "+widgets.GBs(soc.ANEBWCombined)))
	}
	return lines
}

// ---------------------------------------------------------------------------
// Memory

func (a *App) memoryLines(h *model.Host, w, hgt int) []string {
	th := a.cfg.Theme
	s := h.Latest
	if s == nil {
		return a.waiting(h)
	}
	m := s.Memory
	if m.Total == 0 {
		return a.na()
	}
	usedFrac := float64(m.Used) / float64(m.Total)
	l1 := widgets.Join(th.Mem.Bold(true).Render("used ")+widgets.Bytes(float64(m.Used))+th.Dim.Render("/"+widgets.Bytes(float64(m.Total))), th.LoadStyle(usedFrac*100).Render(fmt.Sprintf("%.0f%%", usedFrac*100)), w)
	lines := []string{l1, widgets.Bar(usedFrac, w, th.Mem, th.Empty)}
	if m.SwapTotal > 0 {
		sf := float64(m.SwapUsed) / float64(m.SwapTotal)
		lines = append(lines, widgets.Join(th.Swap.Bold(true).Render("swap ")+widgets.Bytes(float64(m.SwapUsed))+th.Dim.Render("/"+widgets.Bytes(float64(m.SwapTotal))), th.LoadStyle(sf*100).Render(fmt.Sprintf("%.0f%%", sf*100)), w))
		if hgt >= 5 {
			lines = append(lines, widgets.Bar(sf, w, th.Swap, th.Empty))
		}
	} else {
		lines = append(lines, th.Dim.Render("swap none"))
	}
	ps := th.Good
	switch {
	case m.PressureLevel >= 4:
		ps = th.Crit
	case m.PressureLevel >= 2:
		ps = th.Warn
	}
	state := m.PressureState
	if state == "" {
		state = "n/a"
	}
	lines = append(lines, "pressure "+ps.Render(state)+th.Dim.Render(fmt.Sprintf(" %.0f%%", m.PressureApprox)))
	if hgt >= len(lines)+1 {
		extra := "avail " + widgets.Bytes(float64(m.Available))
		if m.Compressed > 0 {
			extra += "  compressed " + widgets.Bytes(float64(m.Compressed))
		}
		lines = append(lines, th.Dim.Render(extra))
	}
	if hgt >= len(lines)+1 {
		lines = append(lines, widgets.Spark(h.Series.Get("mem.used").Values(w), w, 0, float64(m.Total), th.Mem))
	}
	return lines
}
