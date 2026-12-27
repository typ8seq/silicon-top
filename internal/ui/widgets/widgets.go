// Package widgets contains small pure renderers: bars, sparklines, stacked
// charts and unit formatting. They return strings (possibly ANSI-styled)
// and never touch application state, which keeps them trivially testable.
package widgets

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var blocks = []rune("▁▂▃▄▅▆▇█")

// Bar renders a horizontal bar of width cells filled to frac (0..1).
func Bar(frac float64, width int, fill, empty lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	frac = clamp01(frac)
	n := int(math.Round(frac * float64(width)))
	return fill.Render(strings.Repeat("█", n)) + empty.Render(strings.Repeat("░", width-n))
}

// Spark renders vals as a one-line sparkline of exactly width cells, newest
// value at the right. Values are scaled between lo and hi; when hi <= lo the
// range is taken from the data. Missing history is left blank on the left.
func Spark(vals []float64, width int, lo, hi float64, style lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	if len(vals) > width {
		vals = vals[len(vals)-width:]
	}
	if hi <= lo {
		lo, hi = math.Inf(1), math.Inf(-1)
		for _, v := range vals {
			lo = math.Min(lo, v)
			hi = math.Max(hi, v)
		}
		if lo == hi {
			lo, hi = 0, math.Max(hi, 1)
		}
		if math.IsInf(lo, 0) {
			lo, hi = 0, 1
		}
		lo = 0 // sparklines read better anchored at zero
	}
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", width-len(vals)))
	for _, v := range vals {
		b.WriteRune(level(v, lo, hi))
	}
	return style.Render(b.String())
}

// SparkRange is Spark scaled between the data's own min and max instead of
// being anchored at zero. Use it for series whose interesting variation is
// small relative to their magnitude (temperatures, fan rpm, frequencies).
func SparkRange(vals []float64, width int, style lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	if len(vals) > width {
		vals = vals[len(vals)-width:]
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range vals {
		lo = math.Min(lo, v)
		hi = math.Max(hi, v)
	}
	if math.IsInf(lo, 0) || hi-lo < 1e-9 {
		// flat: draw a mid-level line so it reads as "steady", not "zero"
		var b strings.Builder
		b.WriteString(strings.Repeat(" ", width-len(vals)))
		for range vals {
			b.WriteRune(blocks[3])
		}
		return style.Render(b.String())
	}
	return Spark(vals, width, lo, hi, style)
}

func level(v, lo, hi float64) rune {
	if hi <= lo {
		return blocks[0]
	}
	f := clamp01((v - lo) / (hi - lo))
	i := int(math.Round(f * float64(len(blocks)-1)))
	return blocks[i]
}

// Stack renders layered series as a stacked chart of width×height cells.
// layers[i] is the i-th layer (bottom first); every layer must have the same
// length (newest last). Each column is scaled against the maximum stacked
// total so the chart is comparable across time. Returns height lines, top
// first.
func Stack(layers [][]float64, width, height int, styles []lipgloss.Style, empty lipgloss.Style) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	n := 0
	for _, l := range layers {
		n = max(n, len(l))
	}
	n = min(n, width)
	totals := make([]float64, n)
	var peak float64
	for col := range n {
		for _, l := range layers {
			if idx := len(l) - n + col; idx >= 0 && idx < len(l) {
				totals[col] += math.Max(l[idx], 0)
			}
		}
		peak = math.Max(peak, totals[col])
	}
	if peak <= 0 {
		peak = 1
	}
	// cells[row][col] -> (layer index, partial level 0..8); -1 layer = empty
	type cell struct {
		layer int
		lvl   int
	}
	grid := make([][]cell, height)
	for r := range grid {
		grid[r] = make([]cell, width)
		for c := range grid[r] {
			grid[r][c] = cell{layer: -1}
		}
	}
	units := float64(height) * 8 // eighth-cells per column
	for col := range n {
		x := width - n + col
		pos := 0.0 // eighths filled so far from the bottom
		for li, l := range layers {
			idx := len(l) - n + col
			if idx < 0 || idx >= len(l) {
				continue
			}
			h := math.Max(l[idx], 0) / peak * units
			end := pos + h
			for e := math.Floor(pos); e < end && e < units; e++ {
				row := height - 1 - int(e)/8
				sub := int(e) % 8
				// fill of this eighth within the cell: cells are drawn as the
				// highest eighth reached by this layer
				c := &grid[row][x]
				c.layer = li
				c.lvl = max(c.lvl, sub+1)
				if end-e < 1 && end < units { // partial eighth: round
					if end-e < 0.5 {
						c.lvl = max(c.lvl-1, 0)
					}
				}
			}
			pos = end
		}
	}
	lines := make([]string, height)
	for r := range height {
		var b strings.Builder
		var runStyle int = -2
		var run strings.Builder
		flush := func() {
			if run.Len() == 0 {
				return
			}
			if runStyle < 0 {
				b.WriteString(empty.Render(run.String()))
			} else {
				b.WriteString(styles[runStyle%len(styles)].Render(run.String()))
			}
			run.Reset()
		}
		for c := range width {
			cl := grid[r][c]
			st := cl.layer
			if st != runStyle {
				flush()
				runStyle = st
			}
			if cl.layer < 0 || cl.lvl <= 0 {
				run.WriteRune(' ')
			} else {
				run.WriteRune(blocks[min(cl.lvl, 8)-1])
			}
		}
		flush()
		lines[r] = b.String()
	}
	return lines
}

func clamp01(f float64) float64 {
	if math.IsNaN(f) {
		return 0
	}
	return math.Max(0, math.Min(1, f))
}

// ---------------------------------------------------------------------------
// Units

// Bytes formats a byte count with a binary-ish 1024 scale ("11.6 GB").
func Bytes(b float64) string {
	return scale(b, 1024, []string{"B", "KB", "MB", "GB", "TB"})
}

// BytesRate formats bytes per second.
func BytesRate(bps float64) string {
	return Bytes(bps) + "/s"
}

// KBRate formats kilobytes per second (mactop disk rates are KB/s).
func KBRate(kbps float64) string {
	return Bytes(kbps*1024) + "/s"
}

// Watts formats watts with sensible precision.
func Watts(w float64) string {
	switch {
	case w >= 100:
		return fmt.Sprintf("%.0fW", w)
	case w >= 10:
		return fmt.Sprintf("%.1fW", w)
	default:
		return fmt.Sprintf("%.2fW", w)
	}
}

// MHz formats a frequency in MHz as GHz when large.
func MHz(mhz float64) string {
	if mhz >= 1000 {
		return fmt.Sprintf("%.2fGHz", mhz/1000)
	}
	return fmt.Sprintf("%.0fMHz", mhz)
}

// Celsius formats a temperature.
func Celsius(c float64) string {
	return fmt.Sprintf("%.0f°C", c)
}

// Pct formats a percentage with one decimal and fixed width.
func Pct(p float64) string {
	return fmt.Sprintf("%5.1f%%", p)
}

// GBs formats GB/s bandwidth.
func GBs(v float64) string {
	return fmt.Sprintf("%.1f GB/s", v)
}

func scale(v, base float64, units []string) string {
	i := 0
	for v >= base && i < len(units)-1 {
		v /= base
		i++
	}
	switch {
	case i == 0:
		return fmt.Sprintf("%.0f %s", v, units[i])
	case v >= 100:
		return fmt.Sprintf("%.0f %s", v, units[i])
	default:
		return fmt.Sprintf("%.1f %s", v, units[i])
	}
}

// ---------------------------------------------------------------------------
// Text helpers

// Fit pads or truncates s (ANSI-aware) to exactly width cells.
func Fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := ansi.StringWidth(s)
	if w > width {
		return ansi.Truncate(s, width, "…")
	}
	return s + strings.Repeat(" ", width-w)
}

// Right right-aligns s in width cells.
func Right(s string, width int) string {
	w := ansi.StringWidth(s)
	if w >= width {
		return ansi.Truncate(s, width, "")
	}
	return strings.Repeat(" ", width-w) + s
}

// Join joins left and right with right-alignment of right within width.
func Join(left, right string, width int) string {
	lw, rw := ansi.StringWidth(left), ansi.StringWidth(right)
	if lw+rw+1 > width {
		if rw+2 >= width {
			return Fit(right, width)
		}
		return Fit(left, width-rw-1) + " " + right
	}
	return left + strings.Repeat(" ", width-lw-rw) + right
}

// Lines splits s and pads/truncates to exactly height lines of width cells.
func Lines(s string, width, height int) []string {
	raw := strings.Split(s, "\n")
	out := make([]string, height)
	for i := range height {
		if i < len(raw) {
			out[i] = Fit(raw[i], width)
		} else {
			out[i] = strings.Repeat(" ", width)
		}
	}
	return out
}
